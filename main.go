package main

import (
	"context"
	"encoding/binary"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/go-ble/ble"
	"github.com/go-ble/ble/linux"
	"github.com/go-ble/ble/linux/hci/cmd"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	yaml "gopkg.in/yaml.v2"
)

var metrics = make(map[string]Metric)

type Metric struct {
	Temperature int
	Humidity    int
	Battery     int
	Voltage     int
	Up          int
}

type Sensor struct {
	MAC        string `yaml:"mac"`
	Location   string `yaml:"location"`
	LastSeen   time.Time
	Metrics    []Metric
	LastMetric Metric
}

func (s *Sensor) resetMetrics() {
	s.Metrics = nil
}

type Config struct {
	Sensors []Sensor `yaml:"sensors"`
}

var sensors = map[string]Sensor{}
var verbose = flag.Bool("v", false, "Verbose output")

var (
	temperature = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "mijia_temperature",
		Help: "The temperature in °C",
	}, []string{
		"location",
	})
	humidity = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "mijia_humidity",
		Help: "The humidity in %",
	}, []string{
		"location",
	})
	battery = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "mijia_battery",
		Help: "The battery level in %",
	}, []string{
		"location",
	})
	voltage = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "mijia_voltage",
		Help: "The voltage in mV",
	}, []string{
		"location",
	})
	up = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "mijia_up",
		Help: "The up/down state",
	}, []string{
		"location",
	})
)

func readFile(filePath string, cfg *Config) {
	f, err := os.Open(filePath)
	if err != nil {
		log.Fatalln(err)
	}
	defer f.Close()

	decoder := yaml.NewDecoder(f)
	err = decoder.Decode(cfg)
	if err != nil {
		log.Fatalln(err)
	}
}

func advHandler(a ble.Advertisement) {
	if sensor, found := sensors[a.Addr().String()]; found && len(a.ServiceData()) > 0 &&
		len(a.ServiceData()[0].Data) > 10 {

		mac := a.Addr().String()
		data := a.ServiceData()[0].Data
		temp := int(binary.BigEndian.Uint16(data[6:8]))
		humidity := int(data[8])
		battery := int(data[9])
		batteryMv := int(binary.BigEndian.Uint16(data[10:12]))

		metric := Metric{Temperature: temp, Humidity: humidity, Battery: battery, Voltage: batteryMv, Up: 1}
		sensor.Metrics = append(sensor.Metrics, metric)
		sensor.LastMetric = metric
		sensor.LastSeen = time.Now()

		sensors[mac] = sensor

		if *verbose {
			fmt.Printf("%s : T[%d°] - H[%d%%] - B[%d%%] - BmV[%d]\n", mac, temp, humidity, battery, batteryMv)
		}
		return
	}
}

func getAvgMetric(metrics []Metric) *Metric {
	if len(metrics) == 0 {
		return &Metric{}
	}
	l := len(metrics)
	totalTemp := 0
	totalHumidity := 0
	totalBattery := 0
	totalVoltage := 0
	for _, metric := range metrics {
		totalTemp = totalTemp + metric.Temperature
		totalHumidity = totalHumidity + metric.Humidity
		totalBattery = totalBattery + metric.Battery
		totalVoltage = totalVoltage + metric.Voltage
	}
	m := Metric{Temperature: totalTemp / l, Humidity: totalHumidity / l, Battery: totalBattery / l, Voltage: totalVoltage / l}

	return &m
}

func registerMetric(loc string, m Metric) {
	if m.Up == 1 {
		temperature.WithLabelValues(loc).Set(float64(m.Temperature) / 10)
		humidity.WithLabelValues(loc).Set(float64(m.Humidity))
		battery.WithLabelValues(loc).Set(float64(m.Battery))
		voltage.WithLabelValues(loc).Set(float64(m.Voltage))
		up.WithLabelValues(loc).Set(float64(m.Up))
	} else {
		temperature.Delete(prometheus.Labels{"location": loc})
		humidity.Delete(prometheus.Labels{"location": loc})
		battery.Delete(prometheus.Labels{"location": loc})
		voltage.Delete(prometheus.Labels{"location": loc})
		up.WithLabelValues(loc).Set(float64(m.Up))
	}
}

func setMetrics() {
	for _, sensor := range sensors {
		// m := getAvgMetric(sensor.Metrics)
		m := sensor.LastMetric
		registerMetric(sensor.Location, m)
		sensor.resetMetrics()
	}
}

func metricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setMetrics()
		next.ServeHTTP(w, r)
	})
}

func checkSensorLastSeen(sensor Sensor) {
	if time.Since(sensor.LastSeen) > 5*time.Minute {
		sensor.LastMetric = Metric{Up: 0}
	}
}

func main() {
	configFile := flag.String("c", "config.yml", "Configuration file")
	port := flag.String("p", "2115", "Server port")
	flag.Parse()

	var cfg Config
	readFile(*configFile, &cfg)

	for _, sensor := range cfg.Sensors {
		sensors[sensor.MAC] = Sensor{Location: sensor.Location}
	}

	d, err := linux.NewDevice()
	if err != nil {
		log.Fatalf("Can't get device: %s\n", err.Error())
		os.Exit(1)
	}

	if err := d.HCI.Send(&cmd.LESetScanParameters{
		LEScanType:           0x00,   // 0x00: passive
		LEScanInterval:       0x4000, // 0x0004 - 0x4000; N * 0.625msec
		LEScanWindow:         0x4000, // 0x0004 - 0x4000; N * 0.625msec
		OwnAddressType:       0x00,   // 0x00: public
		ScanningFilterPolicy: 0x00,   // 0x00: accept all
	}, nil); err != nil {
		log.Fatalf("Can't set scan parameters: %s\n", err.Error())
	}

	go func() {
		for {
			ctx := ble.WithSigHandler(context.WithTimeout(
				context.Background(), 10*time.Minute))

			err = d.Scan(ctx, true, advHandler)

			if err != nil && err != context.DeadlineExceeded {
				log.Fatalf("Error with scan: %s\n", err.Error())
			}
		}
	}()

	// Every minute check if the sensor is still up
	go func() {
		time.Sleep(1 * time.Minute)
		for _, sensor := range sensors {
			checkSensorLastSeen(sensor)
		}
	}()

	log.Printf("Starting server at :%s\n", *port)
	http.Handle("/metrics", metricsMiddleware(promhttp.Handler()))
	err = http.ListenAndServe(fmt.Sprintf(":%s", *port), nil)
	if err != nil {
		log.Fatalln(err)
	}
}
