package main

import (
	"math"
	"slices"
	"strings"
	"time"
)

type allergenSpec struct {
	name     string
	moderate float64
	high     float64
	fmtStr   string
	peaks    map[string]float64
	values   []*float64
}

func dailyMax(times []string, vals []*float64) map[string]float64 {
	out := make(map[string]float64)
	for i, t := range times {
		if i >= len(vals) || vals[i] == nil || len(t) < 10 {
			continue
		}
		day := t[:10]
		if cur, ok := out[day]; !ok || *vals[i] > cur {
			out[day] = *vals[i]
		}
	}
	return out
}

func linScale(v, inMin, inMax, outMin, outMax float64) float64 {
	r := math.Max(0, math.Min(1, (v-inMin)/(inMax-inMin)))
	return outMin + (outMax-outMin)*r
}

// shortcut: índice meteorológico AirAware (0-100), estima condiciones favorables al moho sin captador físico de esporas.
func moldPotential(rh, leafWet, precip, temp, windKmh, dewPoint float64) float64 {
	var hScore, pScore, tScore, wScore float64
	switch {
	case rh >= 80:
		hScore = linScale(rh, 80, 100, 80, 100)
	case rh >= 65:
		hScore = linScale(rh, 65, 80, 40, 80)
	case rh >= 50:
		hScore = linScale(rh, 50, 65, 0, 40)
	}
	switch {
	case precip >= 10:
		pScore = linScale(precip, 10, 20, 80, 100)
	case precip >= 2:
		pScore = linScale(precip, 2, 10, 40, 80)
	case precip > 0:
		pScore = linScale(precip, 0.1, 2, 10, 40)
	}
	switch {
	case temp >= 15 && temp <= 30:
		tScore = 100
	case temp >= 5 && temp < 15:
		tScore = linScale(temp, 5, 15, 0, 100)
	case temp > 30 && temp <= 40:
		tScore = linScale(temp, 30, 40, 100, 0)
	}
	windMS := windKmh / 3.6
	switch {
	case windMS < 2:
		wScore = 100
	case windMS < 5:
		wScore = linScale(windMS, 2, 5, 100, 50)
	case windMS < 10:
		wScore = linScale(windMS, 5, 10, 50, 0)
	}
	lwScore := math.Max(0, math.Min(100, leafWet))
	weighted := 0.30*hScore + 0.25*lwScore + 0.20*pScore + 0.15*tScore + 0.10*wScore

	mod := -3.0
	if dep := temp - dewPoint; dep <= 2 {
		mod = 5
	} else if dep <= 5 {
		mod = 2
	}
	return math.Max(0, math.Min(100, math.Round(weighted+mod)))
}

// shortcut: Salsola, Ciprés y Plátano no existen en CAMS/Open-Meteo, se avisa por calendario aerobiológico REAREMUR (Murcia).
var seasons = []struct {
	name          string
	peaks, active []time.Month
	window        string
}{
	{"Salsola", []time.Month{5, 8, 9}, []time.Month{4, 6, 7, 10}, "abr-oct, picos may y ago-sep"},
	{"Ciprés/Ariz.", []time.Month{1, 2}, []time.Month{11, 12, 3}, "nov-mar, pico ene-feb"},
	{"Plátano somb.", []time.Month{3, 4}, nil, "mar-abr"},
}

func seasonalStatus(month time.Month, peakMonths, activeMonths []time.Month) string {
	for _, m := range peakMonths {
		if month == m {
			return style(cRed, "● Pico habitual")
		}
	}
	for _, m := range activeMonths {
		if month == m {
			return style(cYellow, "● En temporada")
		}
	}
	return style(cDim, "○ Fuera de temporada")
}

func at[T any](xs []T, i int) (v T) {
	if i >= 0 && i < len(xs) {
		return xs[i]
	}
	return v
}

func allergens(w WeatherResp, a AirResp) []allergenSpec {
	h, d := a.Hourly, w.Daily
	mold := map[string]float64{}
	for i, day := range d.Time {
		rh, lw, rain := at(d.HumidityMean, i), at(d.LeafWetnessMean, i), at(d.PrecipSum, i)
		temp, wind, dew := at(d.TempMean, i), at(d.WindMean, i), at(d.DewPointMean, i)
		if rh != nil && lw != nil && rain != nil && temp != nil && wind != nil && dew != nil {
			mold[day] = moldPotential(*rh, *lw, *rain, *temp, *wind, *dew)
		}
	}
	specs := []allergenSpec{
		{"Gramíneas", 25, 50, "%.1f", nil, h.Grass},
		{"Olivo", 50, 200, "%.1f", nil, h.Olive},
		{"Artemisa", 10, 25, "%.1f", nil, h.Mugwort},
		{"Potencial moho", 25, 55, "%.0f", mold, nil},
		{"Polvo/Calima", 25, 50, "%.1f", nil, h.Dust},
		{"PM10", 20, 45, "%.1f", nil, h.PM10},
		{"Ambrosía", 10, 25, "%.1f", nil, h.Ragweed},
		{"Abedul", 30, 80, "%.1f", nil, h.Birch},
		{"Aliso", 30, 80, "%.1f", nil, h.Alder},
	}
	for i, s := range specs {
		if s.peaks == nil {
			specs[i].peaks = dailyMax(h.Time, s.values)
		}
	}
	return specs
}

func (s allergenSpec) key() string {
	if s.name == "Potencial moho" {
		return "Moho"
	}
	return s.name
}

// Compara solo horas completas con datos coincidentes de ambas fuentes.
func windows(w WeatherResp, a AirResp, specs []allergenSpec, profile map[string]string) [3]string {
	var result [3]string
	best := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	h := w.Hourly
	day, _, _ := strings.Cut(w.Current.Time, "T")
	for i, t := range h.Time {
		if t < w.Current.Time || len(t) != 16 || !strings.HasPrefix(t, day+"T") {
			continue
		}
		start, err := time.Parse("2006-01-02T15:04", t)
		if err != nil || start.Hour() < 7 || start.Hour() > 21 {
			continue
		}
		j := slices.Index(a.Hourly.Time, t)
		aq, dust := at(a.Hourly.AQI, j), at(a.Hourly.Dust, j)
		temp, rain, wind, uv := at(h.Apparent, i), at(h.Rain, i), at(h.Wind, i), at(h.UV, i)
		if aq == nil || dust == nil || temp == nil || rain == nil || wind == nil || uv == nil ||
			*aq > 40 || *dust >= 25 || *rain >= 40 || *wind > 30 {
			continue
		}
		score := *aq/40 + *dust/25
		for _, s := range specs {
			if _, ok := profile[s.key()]; !ok || s.key() == "Moho" {
				continue
			}
			v := at(s.values, j)
			if v == nil || *v >= s.high {
				score = math.Inf(1)
				break
			}
			score += *v / s.moderate
		}
		for k, v := range []float64{score, score + math.Abs(*temp-20)/5 + *uv/3 + *wind/20, score + math.Abs(*temp-16)/5 + *uv/2 + *wind/15} {
			if k > 0 && (*temp < 5 || *temp > 30 || *uv >= 6) {
				continue
			}
			if v < best[k] {
				best[k] = v
				result[k] = formatClock(t) + "–" + start.Add(time.Hour).Format("15:04")
			}
		}
	}
	return result
}
