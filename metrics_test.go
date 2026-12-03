package main

import "testing"

func TestAverageSensorReadings(t *testing.T) {
	readings := []Metric{
		{Temperature: 1950, Humidity: 45, Battery: 87, Voltage: 2890},
		{Temperature: 2050, Humidity: 49, Battery: 89, Voltage: 2910},
	}
	want := Metric{Temperature: 2000, Humidity: 47, Battery: 88, Voltage: 2900}
	if got := getAvgMetric(readings); *got != want {
		t.Fatalf("average = %+v, want %+v", *got, want)
	}
}
