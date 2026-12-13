package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func ptr[T any](v T) *T { return &v }

func TestHourlyCharts(t *testing.T) {
	const day = "2026-04-01"
	var a AirResp
	a.Hourly.Time = []string{day + "T00:00", day + "T03:00"}
	a.Hourly.Grass = []*float64{ptr(0.), ptr(12.)}
	a.Hourly.PM10 = []*float64{nil, ptr(20.)}
	var b bytes.Buffer
	r := report{Writer: &b, width: 60, mode: "polen"}
	r.pollen(a, allergens(WeatherResp{}, a), []string{day}, day, day+"T03:00", nil)
	_, charts, ok := strings.Cut(b.String(), "EVOLUCIÓN DE HOY")
	if !ok || !strings.Contains(charts, "12.0 granos/m³ a las 03:00") || !strings.Contains(charts, "20.0 µg/m³ a las 03:00") {
		t.Fatal(charts)
	}
	if !strings.Contains(charts, "│  · · ") || !strings.Contains(charts, "│· · · ") || strings.Count(charts, "00    03") != 2 {
		t.Fatal("las horas sin datos no deben desplazar las barras ni confundirse con ceros")
	}
}

func TestLoadConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	example, err := loadConfig("config.example.json")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Name != example.Name || *cfg.Latitude != *example.Latitude || *cfg.Longitude != *example.Longitude || len(cfg.Profile) != 0 || len(example.Profile) != 0 {
		t.Fatal("missing config should use the public example location without a profile")
	}

	for _, tc := range []struct {
		json     string
		wantOK   bool
		wantName string
	}{
		{`{"name":"Mi casa","latitude":0,"longitude":0,"profile":{"Olivo":"nota de prueba"}}`, true, "Mi casa"},
		{`{"latitude":1.2345,"longitude":-2.3456}`, true, "1.2345, -2.3456"},
		{`{"latitude":0}`, false, ""},
		{`{"latitude":91,"longitude":0}`, false, ""},
		{`{"latitude":0,"longitude":181}`, false, ""},
		{`{"latitude":0,"longitude":null}`, false, ""},
		{`{"latitude":0,"longitude":0,"lab":{"date":"2025-01-01","tests":[{"name":"A","ige":null}]}}`, false, ""},
		{`{`, false, ""},
	} {
		if err := os.WriteFile(path, []byte(tc.json), 0600); err != nil {
			t.Fatal(err)
		}
		cfg, err := loadConfig(path)
		if (err == nil) != tc.wantOK {
			t.Fatalf("loadConfig(%s): unexpected error result: %v", tc.json, err)
		}
		if tc.wantOK && cfg.Name != tc.wantName {
			t.Fatalf("loadConfig(%s): got name %q, want %q", tc.json, cfg.Name, tc.wantName)
		}
		if tc.wantOK && tc.wantName == "Mi casa" && (*cfg.Latitude != 0 || *cfg.Longitude != 0 || cfg.Profile["Olivo"] != "nota de prueba") {
			t.Fatal("local coordinates and profile should override the public defaults")
		}
	}
}

func TestIgEClasses(t *testing.T) {
	for _, tc := range []struct {
		v     float64
		class int
	}{
		{0, 0}, {0.34, 0}, {0.35, 1}, {0.70, 2}, {3.5, 3}, {17.5, 4}, {50, 5}, {100, 5}, {100.01, 6},
	} {
		if got := igeClass(tc.v); got != tc.class {
			t.Errorf("%g: clase %d, se esperaba %d", tc.v, got, tc.class)
		}
	}
}

func TestPersonalForecast(t *testing.T) {
	var lab labResults
	if err := json.Unmarshal([]byte(`{"date":"2024-02-01","tests":[
		{"name":"Olivo","component":"Ejemplo","ige":18.25,"featured":true},
		{"name":"Salsola","component":"Otro","ige":1,"featured":true},
		{"name":"Olivo","ige":0.1}
	]}`), &lab); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	r := report{Writer: &b, width: 80, lab: lab}
	r.personalToday("2025-09-01", allergens(WeatherResp{}, AirResp{}))
	if !strings.Contains(b.String(), "Muy alta") || !strings.Contains(b.String(), "Sin datos") || !strings.Contains(b.String(), "Pico habitual") || strings.Contains(b.String(), "18.25") {
		t.Fatal(b.String())
	}
	b.Reset()
	r.profile(nil)
	if !strings.Contains(b.String(), "18.25") || !strings.Contains(b.String(), "EXTRACTOS") || !strings.Contains(b.String(), "Negativa") {
		t.Fatal(b.String())
	}
}

func TestDailyMaxAndRender(t *testing.T) {
	previousNoColor := noColor
	t.Cleanup(func() { noColor = previousNoColor })
	noColor = true
	times := []string{"2026-11-16T00:00", "2026-11-16T12:00", "2026-11-17T08:00"}
	vals := []*float64{ptr(12.5), ptr(64.0), nil}
	peaks := dailyMax(times, vals)

	if peaks["2026-11-16"] != 64.0 {
		t.Fatalf("expected peak 64.0, got %v", peaks["2026-11-16"])
	}
	if _, ok := peaks["2026-11-17"]; ok {
		t.Fatalf("expected nil day to be absent from peaks")
	}
	if compass(270) != "O" || compass(355) != "N" || compass(225) != "SO" {
		t.Fatalf("unexpected compass conversion: 270=%s 355=%s 225=%s", compass(270), compass(355), compass(225))
	}

	var w WeatherResp
	w.Current.Time = "2026-11-16T09:30"
	w.Current.Temp = ptr(18.4)
	w.Current.Apparent = ptr(17.2)
	w.Current.Humidity = ptr(55)
	w.Current.WeatherCode = ptr(0)
	w.Current.WindSpeed = ptr(12.0)
	w.Current.WindDir = ptr(90)
	w.Current.WindGusts = ptr(22.0)
	w.Daily.Time = []string{"2026-11-16", "2026-11-17"}
	w.Daily.Code = []*int{ptr(0), ptr(61)}
	w.Daily.TempMin = []*float64{ptr(10.0), ptr(12.0)}
	w.Daily.TempMax = []*float64{ptr(23.0), ptr(21.5)}
	w.Daily.TempMean = []*float64{ptr(15.4), ptr(20.0)}
	w.Daily.HumidityMean = []*float64{ptr(62.0), ptr(85.0)}
	w.Daily.DewPointMean = []*float64{ptr(7.5), ptr(18.5)}
	w.Daily.LeafWetnessMean = []*float64{ptr(29.0), ptr(80.0)}
	w.Daily.PrecipProb = []*int{ptr(0), ptr(65)}
	w.Daily.PrecipSum = []*float64{ptr(0.0), ptr(3.4)}
	w.Daily.WindMax = []*float64{ptr(15.0), ptr(28.0)}
	w.Daily.WindMean = []*float64{ptr(8.0), ptr(6.0)}
	w.Daily.GustsMax = []*float64{ptr(26.0), ptr(52.0)}
	w.Daily.WindDir = []*int{ptr(90), ptr(225)}
	w.Daily.UVMax = []*float64{ptr(3.6), ptr(2.8)}
	w.Daily.Sunrise = []string{"2026-11-16T07:47", "2026-11-17T07:48"}
	w.Daily.Sunset = []string{"2026-11-16T17:54", "2026-11-17T17:53"}

	var a AirResp
	a.Current.AQI = ptr(18.0)
	a.Current.PM25 = ptr(4.2)
	a.Current.PM10 = ptr(9.1)
	a.Hourly.Time = times
	a.Hourly.AQI = []*float64{ptr(18.0), ptr(24.0), nil}
	a.Hourly.Olive = []*float64{ptr(10.0), ptr(64.0), nil}

	var buf bytes.Buffer
	r := report{Writer: &buf, width: 80}
	r.render(w, a, "", nil)
	out := buf.String()
	if strings.Contains(out, "Tu perfil") {
		t.Fatal("public output should not show the profile column")
	}
	if !strings.Contains(out, "Viento 28 km/h SO") || !strings.Contains(out, "Rachas 52 km/h") {
		t.Fatal("la previsión debe distinguir la velocidad del viento de las rachas")
	}

	if low, high := moldPotential(45, 5, 0, 20, 25, 5), moldPotential(85, 80, 5, 20, 5, 19); !(low < 25 && high >= 55) {
		t.Fatalf("unexpected moldPotential scores: dry=%v wet=%v", low, high)
	}

	for _, want := range []string{"TOTANA (Murcia)", "EAQI 18 · Buena", "Olivo", "Potencial moho", "Sin datos hoy: Ambrosía, Abedul, Aliso", "Salsola", "Ciprés/Ariz.", "● En temporada", "64.0", "● Moderado", "Lluvia débil", "3.4 mm"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in output:\n%s", want, out)
		}
	}

	a.Hourly.Ragweed = []*float64{ptr(0.0), ptr(14.2), nil}
	buf.Reset()
	r.render(w, a, "Madrid", map[string]string{"Ambrosía": "nota de prueba", "Salsola": "nota estacional", "Abedul": "90"})
	out = buf.String()
	if !strings.Contains(out, "Madrid") {
		t.Fatalf("expected custom location name in header:\n%s", out)
	}
	if !strings.Contains(out, "Ambrosía") || !strings.Contains(out, "14.2") {
		t.Fatalf("expected active Ambrosía row when >=1.0:\n%s", buf.String())
	}
	for _, want := range []string{"Tu perfil", "Máximo de hoy: 14.2 granos/m³  ● Moderado", "Alto ≥ 25", "Abedul · Máximo de hoy: Sin datos", "Nota personal: 90", "nota de prueba", "nota estacional"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in private output", want)
		}
	}
}

func TestPartialForecast(t *testing.T) {
	var w WeatherResp
	if err := json.Unmarshal([]byte(`{"current":{"time":"2026-05-07T10:15"},"daily":{"time":["2026-05-06","2026-05-07","2026-05-08"],"temperature_2m_max":[42,null]}}`), &w); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	r := report{Writer: &b, width: 80}
	r.render(w, AirResp{}, "Prueba", nil)
	if strings.Contains(b.String(), "42.0°") || strings.Contains(b.String(), "0.0°C") || !strings.Contains(b.String(), "Hoy 07 may") {
		t.Fatal(b.String())
	}
}

func TestProfileWindow(t *testing.T) {
	var w WeatherResp
	var a AirResp
	w.Current.Time = "2026-05-07T09:15"
	w.Hourly.Time = []string{"2026-05-07T10:00", "2026-05-07T11:00"}
	w.Hourly.Apparent = []*float64{ptr(20.), ptr(19.)}
	w.Hourly.Rain = []*int{ptr(0), ptr(0)}
	w.Hourly.Wind = []*float64{ptr(6.), ptr(6.)}
	w.Hourly.UV = []*float64{ptr(1.), ptr(1.)}
	a.Hourly.Time = w.Hourly.Time
	a.Hourly.AQI = []*float64{ptr(10.), ptr(15.)}
	a.Hourly.Dust = []*float64{ptr(0.), ptr(0.)}
	a.Hourly.Olive = []*float64{ptr(220.), ptr(5.)}
	if got := windows(w, a, allergens(w, a), map[string]string{"Olivo": "nota"}); got[0] != "11:00–12:00" {
		t.Fatal(got)
	}
	a.Hourly.Olive[1] = nil
	if got := windows(w, a, allergens(w, a), map[string]string{"Olivo": "nota"}); got != [3]string{} {
		t.Fatal(got)
	}
}

func TestCache(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"current":{"temperature_2m":12}}`)) }))
	defer s.Close()
	var first, second WeatherResp
	if err := fetch(s.Client(), s.URL, &first); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if err := fetch(s.Client(), s.URL, &second); err != nil || second.Current.Temp == nil || *second.Current.Temp != 12 {
		t.Fatal("no reutilizó la caché", err)
	}
	if err := fetch(s.Client(), s.URL+"?latitude=10", &second); err == nil {
		t.Fatal("reutilizó otra ubicación")
	}
}
