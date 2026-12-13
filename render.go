package main

import (
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strings"
	"time"
)

var noColor = os.Getenv("NO_COLOR") != ""

const (
	cReset  = "\x1b[0m"
	cBold   = "\x1b[1m"
	cDim    = "\x1b[2m"
	cCyan   = "\x1b[36m"
	cGreen  = "\x1b[32m"
	cYellow = "\x1b[33m"
	cRed    = "\x1b[31m"
)

func style(code, s string) string {
	if noColor || code == "" {
		return s
	}
	return code + s + cReset
}

func wmoDesc(code int) string {
	switch code {
	case 0:
		return "Despejado"
	case 1:
		return "Mayormente despejado"
	case 2:
		return "Parcialmente nuboso"
	case 3:
		return "Nuboso"
	case 45, 48:
		return "Niebla"
	case 51, 53, 55, 56, 57:
		return "Llovizna"
	case 61, 80:
		return "Lluvia débil"
	case 63, 81:
		return "Lluvia moderada"
	case 65, 66, 67, 82:
		return "Lluvia fuerte"
	case 71, 73, 75, 77, 85, 86:
		return "Nieve"
	case 95, 96, 99:
		return "Tormenta"
	default:
		return fmt.Sprintf("Código %d", code)
	}
}

func compass(deg int) string {
	dirs := []string{"N", "NE", "E", "SE", "S", "SO", "O", "NO"}
	idx := int(math.Round(float64(((deg%360)+360)%360)/45.0)) % 8
	return dirs[idx]
}

func aqiLabel(aqi float64) (string, string) {
	switch {
	case aqi <= 20:
		return "Buena", cGreen
	case aqi <= 40:
		return "Razonable", cGreen
	case aqi <= 60:
		return "Moderada", cYellow
	case aqi <= 80:
		return "Mala", cRed
	case aqi <= 100:
		return "Muy mala", cRed
	default:
		return "Extrema", cRed
	}
}

func levelBadge(val, mod, high float64) string {
	switch {
	case val >= high:
		return style(cRed, "● Alto")
	case val >= mod:
		return style(cYellow, "● Moderado")
	default:
		return style(cGreen, "● Bajo")
	}
}

func colorTemp(t float64) string {
	s := fmt.Sprintf("%.1f°", t)
	switch {
	case t >= 30:
		return style(cRed, s)
	case t >= 22:
		return style(cYellow, s)
	case t < 10:
		return style(cCyan, s)
	default:
		return s
	}
}

var (
	weekdaysES = [...]string{"Dom", "Lun", "Mar", "Mié", "Jue", "Vie", "Sáb"}
	monthsES   = [...]string{"", "ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sep", "oct", "nov", "dic"}
)

func formatDay(iso string, isToday bool) string {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return iso
	}
	if isToday {
		return fmt.Sprintf("Hoy %02d %s", t.Day(), monthsES[t.Month()])
	}
	return fmt.Sprintf("%s %02d %s", weekdaysES[t.Weekday()], t.Day(), monthsES[t.Month()])
}

func shortDay(iso string) string {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return iso
	}
	return fmt.Sprintf("%s %02d", weekdaysES[t.Weekday()], t.Day())
}

func formatClock(iso string) string {
	if idx := strings.IndexByte(iso, 'T'); idx != -1 && len(iso) >= idx+6 {
		return iso[idx+1 : idx+6]
	}
	return iso
}

func fmtPtr[T any](v *T, format string) string {
	if v == nil {
		return "—"
	}
	return fmt.Sprintf(format, *v)
}

func visibleLen(s string) int {
	n := 0
	inEsc := false
	for _, r := range s {
		if r == '\x1b' {
			inEsc = true
			continue
		}
		if inEsc {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				inEsc = false
			}
			continue
		}
		n++
	}
	return n
}

func padR(s string, w int) string {
	d := w - visibleLen(s)
	if d <= 0 {
		return s
	}
	return s + strings.Repeat(" ", d)
}

func describe[T any](v *T, f func(T) string) string {
	if v == nil {
		return "—"
	}
	return f(*v)
}

func airLabel(v float64) string {
	label, color := aqiLabel(v)
	return style(color, fmt.Sprintf("%.0f · %s", v, label))
}

func uvLabel(v float64) string {
	v = math.Round(v*10) / 10
	label, col := "Bajo", cGreen
	switch {
	case v >= 11:
		label, col = "Extremo", cRed
	case v >= 8:
		label, col = "Muy alto", cRed
	case v >= 6:
		label, col = "Alto", cRed
	case v >= 3:
		label, col = "Moderado", cYellow
	}
	return style(col, fmt.Sprintf("%.1f · %s", v, label))
}

func rainLabel(v int) string {
	s := fmt.Sprintf("%d%%", v)
	if v >= 40 {
		return style(cBold+cCyan, s)
	}
	return s
}

func daylight(dawn, dusk string) string {
	t1, e1 := time.Parse("2006-01-02T15:04", dawn)
	t2, e2 := time.Parse("2006-01-02T15:04", dusk)
	if e1 != nil || e2 != nil {
		return "—"
	}
	m := int(t2.Sub(t1).Minutes())
	return fmt.Sprintf("%s → %s · %dh %02dmin de luz", formatClock(dawn), formatClock(dusk), m/60, m%60)
}

type report struct {
	io.Writer
	width int
	mode  string
	feed  bulletins
	lab   labResults
}

func (r report) section(name string) {
	fmt.Fprintf(r, "\n  %s %s\n", style(cBold+cCyan, name), style(cDim, strings.Repeat("─", max(0, min(78, r.width)-visibleLen(name)-4))))
}

func (r report) line(parts ...string) {
	if r.width < 70 {
		var words []string
		for _, part := range parts {
			if visibleLen(part) > r.width-2 {
				words = append(words, strings.Fields(part)...)
			} else {
				words = append(words, part)
			}
		}
		parts = words
	}
	line := " "
	for _, s := range parts {
		if s == "" {
			continue
		}
		if visibleLen(line)+visibleLen(s)+2 > r.width && len(line) > 1 {
			fmt.Fprintln(r, line)
			line = " "
		}
		line += " " + s
	}
	fmt.Fprintln(r, strings.TrimRight(line, " "))
}

func (r report) render(w WeatherResp, a AirResp, name string, profile map[string]string) {
	c, d := w.Current, w.Daily
	day, _, _ := strings.Cut(c.Time, "T")
	i := slices.Index(d.Time, day)
	days := d.Time[max(i, 0):]
	if len(days) > 7 {
		days = days[:7]
	}
	if name == "" {
		name = "TOTANA (Murcia)"
	}
	temps := describe(at(d.TempMin, i), colorTemp) + " / " + describe(at(d.TempMax, i), colorTemp)
	now := style(cBold, fmtPtr(c.Temp, "%.1f°C"))
	sky := describe(c.WeatherCode, wmoDesc)
	rain := describe(at(d.PrecipProb, i), rainLabel)
	air := describe(a.Current.AQI, airLabel)
	specs := allergens(w, a)
	if r.mode == "compacto" {
		var active []string
		for _, s := range specs {
			if v := s.peaks[day]; v >= s.moderate {
				active = append(active, s.name+" "+levelBadge(v, s.moderate, s.high))
			}
		}
		fmt.Fprintf(r, "%s · %s · %s · %s · Lluvia %s · EAQI %s", name, now, sky, temps, rain, air)
		if len(active) > 0 {
			fmt.Fprint(r, " · ", strings.Join(active, ", "))
		}
		fmt.Fprintln(r)
		return
	}
	r.line(style(cBold+cCyan, name), style(cDim, " · "+formatDay(day, false)+" · "+formatClock(c.Time)))
	peaks := dailyMax(a.Hourly.Time, a.Hourly.AQI)
	if r.mode == "" || r.mode == "hoy" {
		r.line(now, style(cBold, sky), "· Sensación "+fmtPtr(c.Apparent, "%.1f°C"), "· Mín / Máx "+temps)
		r.summary(w, i)
		r.section("HOY")
		r.line("Lluvia   "+rain+" · "+fmtPtr(at(d.PrecipSum, i), "%.1f mm"), "· Ahora "+fmtPtr(c.Precipitation, "%.1f mm"), "· Humedad "+fmtPtr(c.Humidity, "%d%%"))
		r.line("Viento   "+fmtPtr(c.WindSpeed, "%.0f km/h")+" "+describe(c.WindDir, compass), "· Rachas "+fmtPtr(c.WindGusts, "%.0f km/h"), "· Presión "+fmtPtr(c.Pressure, "%.0f hPa"))
		r.line("UV       "+describe(c.UVIndex, uvLabel), "· Máx "+describe(at(d.UVMax, i), uvLabel), "· Rocío "+fmtPtr(c.Dew, "%.1f°C"))
		r.line("Sol      " + daylight(at(d.Sunrise, i), at(d.Sunset, i)))
		r.line("Aire     EAQI " + air)
		if v := at(d.TempMax, i); v != nil {
			var changes []string
			if prev := at(d.TempMax, i-1); prev != nil {
				changes = append(changes, fmt.Sprintf("hoy %+.1f° respecto a ayer", *v-*prev))
			}
			if next := at(d.TempMax, i+1); next != nil {
				changes = append(changes, fmt.Sprintf("mañana %+.1f° respecto a hoy", *next-*v))
			}
			if len(changes) > 0 {
				r.line("Máximas  " + strings.Join(changes, " · "))
			}
		}
		for _, s := range specs {
			if v, ok := s.peaks[day]; ok && v >= s.moderate {
				r.line(padR(levelBadge(v, s.moderate, s.high), 11), s.name+" · máximo previsto hoy")
			}
			if _, ok := profile[s.key()]; ok && s.peaks[at(days, 1)] >= s.high {
				r.line(style(cRed, "● Mañana: nivel alto de "+s.name))
			}
		}
		r.alerts()
		r.personalToday(day, specs)
		win := windows(w, a, specs, profile)
		if win != [3]string{} {
			r.section("HORAS FAVORABLES · orientativas")
			for k, label := range []string{"Ventilar", "Pasear", "Deporte"} {
				if win[k] != "" {
					r.line(padR(label, 10), style(cGreen, win[k]))
				}
			}
		}
	}
	if r.mode == "" || r.mode == "horas" {
		r.hours(w, a)
	}
	if r.mode == "" || r.mode == "aire" {
		r.section("CALIDAD DEL AIRE · µg/m³")
		peak := "—"
		if v, ok := peaks[day]; ok {
			peak = airLabel(v)
		}
		r.line("EAQI "+air, "· Pico hoy "+peak)
		r.line("PM2.5 "+fmtPtr(a.Current.PM25, "%.1f"), "· PM10 "+fmtPtr(a.Current.PM10, "%.1f"), "· Polvo "+fmtPtr(a.Current.Dust, "%.1f"), "· O₃ "+fmtPtr(a.Current.Ozone, "%.1f"), "· NO₂ "+fmtPtr(a.Current.NO2, "%.1f"))
	}
	if r.mode == "" || r.mode == "polen" {
		r.pollen(a, specs, days, day, c.Time, profile)
	}
	if r.mode == "" || r.mode == "semana" {
		r.week(w, max(i, 0), days, peaks)
	}
}

func (r report) summary(w WeatherResp, i int) {
	c, d, h := w.Current, w.Daily, w.Hourly
	var parts []string
	if c.Apparent != nil {
		switch {
		case *c.Apparent <= 5:
			parts = append(parts, "Frío a esta hora.")
		case *c.Apparent >= 32:
			parts = append(parts, "Calor intenso ahora.")
		}
	}
	if p, mm := at(d.PrecipProb, i), at(d.PrecipSum, i); p != nil && mm != nil && *p == 0 && *mm == 0 {
		parts = append(parts, "Sin lluvia prevista hoy.")
	} else {
		for k, t := range h.Time {
			if p := at(h.Rain, k); p != nil && *p >= 40 && t >= c.Time && strings.HasPrefix(t, at(d.Time, i)+"T") {
				parts = append(parts, fmt.Sprintf("Lluvia posible a las %s (%d%%).", formatClock(t), *p))
				break
			}
		}
	}
	if gust := at(d.GustsMax, i); gust != nil && *gust >= 50 {
		parts = append(parts, fmt.Sprintf("Rachas de hasta %.0f km/h.", *gust))
	}
	if len(parts) > 0 {
		r.line(style(cBold, strings.Join(parts, " ")))
	}
}

func (r report) alerts() {
	const link = "https://www.aemet.es/es/eltiempo/prediccion/avisos?k=mur"
	when, err := time.Parse(time.RFC3339, r.feed.Date)
	if err != nil {
		when, err = time.Parse(time.RFC1123Z, r.feed.Date)
	}
	if err != nil || time.Since(when) > 24*time.Hour || time.Since(when) < 0 {
		r.line("AEMET    Murcia · sin boletín actualizado:", link)
		return
	}
	stamp := when.UTC().Format("02/01 15:04 UTC")
	var notices []string
	for _, title := range r.feed.Titles {
		if strings.HasPrefix(title, "Estado completo") {
			if strings.Contains(title, "No hay avisos") {
				r.line(style(cDim, "AEMET    Región de Murcia · sin avisos · "+stamp))
				return
			}
			continue
		}
		if !slices.Contains(notices, title) {
			notices = append(notices, title)
		}
	}
	if len(notices) == 0 {
		r.line("AEMET    Murcia · consultar avisos:", link)
		return
	}
	r.section("AEMET · REGIÓN DE MURCIA · " + stamp)
	for _, s := range notices {
		r.line(style(cYellow, s))
	}
	r.line("Zonas y vigencia:", link)
}

func (r report) hours(w WeatherResp, a AirResp) {
	h := w.Hourly
	r.section("PRÓXIMAS 12 HORAS")
	n := 0
	if r.width >= 64 {
		r.line(style(cDim, "Hora      Temp.    Sens.     Lluvia   Viento      UV     EAQI"))
	}
	for i, t := range h.Time {
		if t < w.Current.Time || n >= 12 {
			continue
		}
		n++
		j := slices.Index(a.Hourly.Time, t)
		clock := formatClock(t)
		if clock == "00:00" {
			r.line(style(cDim, "Mañana"))
		}
		temp, feel := describe(at(h.Temp, i), colorTemp), describe(at(h.Apparent, i), colorTemp)
		rain, wind := describe(at(h.Rain, i), rainLabel), fmtPtr(at(h.Wind, i), "%.0f km/h")
		uv, aq := fmtPtr(at(h.UV, i), "%.1f"), fmtPtr(at(a.Hourly.AQI, j), "%.0f")
		if r.width < 64 {
			r.line(clock, temp, "Sens. "+feel, "Lluvia "+rain, wind, "UV "+uv, "EAQI "+aq)
			continue
		}
		r.line(padR(clock, 9), padR(temp, 8), padR(feel, 9), padR(rain, 8), padR(wind, 11), padR(uv, 6), aq)
	}
	if n == 0 {
		r.line("Sin datos horarios")
	}
}

func (r report) week(w WeatherResp, first int, days []string, peaks map[string]float64) {
	d := w.Daily
	r.section("PRÓXIMOS 7 DÍAS")
	for k, day := range days {
		i := first + k
		title := padR(formatDay(day, k == 0), 11)
		if k == 0 {
			title = style(cBold, title)
		}
		sky := describe(at(d.Code, i), wmoDesc)
		temps := describe(at(d.TempMin, i), colorTemp) + " / " + describe(at(d.TempMax, i), colorTemp)
		rain := describe(at(d.PrecipProb, i), rainLabel) + " · " + fmtPtr(at(d.PrecipSum, i), "%.1f mm")
		wind := "Viento " + fmtPtr(at(d.WindMax, i), "%.0f km/h") + " " + describe(at(d.WindDir, i), compass)
		gusts := "Rachas " + fmtPtr(at(d.GustsMax, i), "%.0f km/h")
		if gust := at(d.GustsMax, i); gust != nil && *gust >= 50 {
			gusts = style(cYellow+cBold, gusts)
		}
		aq := "—"
		if v, ok := peaks[day]; ok {
			_, col := aqiLabel(v)
			aq = style(col, fmt.Sprintf("%.0f", v))
		}
		uv := "UV " + fmtPtr(at(d.UVMax, i), "%.1f")
		if r.width < 76 {
			r.line(title, sky)
			r.line(temps, "· Lluvia "+rain)
			r.line(wind, "· "+gusts)
			r.line(uv, "· EAQI "+aq)
			continue
		}
		r.line(title, padR(sky, 21), padR(temps, 16), "Lluvia "+rain)
		r.line("           ", padR(wind, 19), padR("· "+gusts, 19), "· "+uv, "· EAQI "+aq)
	}
}

func (r report) pollen(a AirResp, specs []allergenSpec, days []string, day, now string, profile map[string]string) {
	r.section("POLEN Y PARTÍCULAS · HOY")
	r.line(style(cDim, "Polen: granos/m³ · Polvo y PM10: µg/m³ · Moho: índice 0–100"))
	r.line(style(cDim, "Nivel según el máximo de hoy. El guion indica que no hay dato."))
	j := -1
	for i, t := range a.Hourly.Time {
		if len(t) == 16 && len(now) >= 13 && t[:13] == now[:13] {
			j = i
			break
		}
	}
	if r.width >= 62 {
		r.line(style(cBold, "Indicador        Nivel         Ahora     Máximo    Hora pico"))
	}
	var quiet, missing []string
	var graphs []allergenSpec
	var trackedSpecs []allergenSpec
	var visible []allergenSpec
	for k, s := range specs {
		_, tracked := profile[s.key()]
		if k >= 6 && !tracked {
			active := false
			for _, v := range s.peaks {
				if v >= 1 {
					active = true
					break
				}
			}
			if !active {
				if _, ok := s.peaks[day]; ok {
					quiet = append(quiet, s.name)
				} else {
					missing = append(missing, s.name)
				}
				continue
			}
		}
		v, ok := s.peaks[day]
		value, badge, peak := "—", "—", "—"
		if ok {
			value = fmt.Sprintf(s.fmtStr, v)
			badge = levelBadge(v, s.moderate, s.high)
			for i, t := range a.Hourly.Time {
				if x := at(s.values, i); v > 0 && x != nil && *x == v && strings.HasPrefix(t, day+"T") {
					peak = formatClock(t)
					break
				}
			}
		}
		visible = append(visible, s)
		cur := fmtPtr(at(s.values, j), s.fmtStr)
		label := s.name
		if tracked {
			label = style(cBold+cCyan, label)
			trackedSpecs = append(trackedSpecs, s)
		}
		if r.width >= 62 {
			r.line(padR(label, 16), padR(badge, 13), padR(cur, 9), padR(value, 9), peak)
		} else {
			r.line(style(cBold, label), badge)
			r.line("  Ahora "+cur, "· Máximo "+value, "· Pico "+peak)
		}
		if r.mode == "polen" && peak != "—" {
			graphs = append(graphs, s)
		}
	}
	if len(quiet) > 0 {
		r.line("Hoy <1 grano/m³:", strings.Join(quiet, ", "))
	}
	if len(missing) > 0 {
		r.line("Sin datos hoy:", strings.Join(missing, ", "))
	}
	if len(trackedSpecs) > 0 {
		r.section("Tu perfil · umbrales ambientales")
		for _, s := range trackedSpecs {
			level := "Sin datos"
			if v, ok := s.peaks[day]; ok {
				level = fmt.Sprintf(s.fmtStr, v) + " " + s.unit() + "  " + levelBadge(v, s.moderate, s.high)
			}
			r.line(style(cBold+cCyan, s.name), "· Máximo de hoy: "+level)
			r.line("  "+style(cGreen, fmt.Sprintf("Bajo < %g", s.moderate)),
				style(cYellow, fmt.Sprintf("· Moderado de %g a < %g", s.moderate, s.high)),
				style(cRed, fmt.Sprintf("· Alto ≥ %g", s.high)))
			if note := profile[s.key()]; note != "" && len(r.lab.Tests) == 0 {
				r.line("  Nota personal: " + note)
			}
		}
	}
	if len(days) > 1 {
		r.outlook(visible, days[:min(5, len(days))])
	}
	if len(graphs) > 0 {
		r.section("EVOLUCIÓN DE HOY · 00–23 h")
		r.line(style(cGreen, "● Bajo"), style(cYellow, "● Moderado"), style(cRed, "● Alto"), "· Sin datos")
		r.line(style(cDim, "Cada gráfico tiene su propia escala."))
		for _, graph := range graphs {
			r.hourlyChart(graph, a.Hourly.Time, day)
		}
	}
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return
	}
	r.section("OTROS PÓLENES · calendario Murcia REAREMUR")
	for _, s := range seasons {
		note := ""
		if len(r.lab.Tests) == 0 {
			note = profile[s.name]
		}
		r.line(padR(s.name, 16), seasonalStatus(t.Month(), s.peaks, s.active), "("+s.window+")", note)
	}
}

func (s allergenSpec) unit() string {
	switch s.key() {
	case "Moho":
		return "puntos"
	case "Polvo/Calima", "PM10":
		return "µg/m³"
	default:
		return "granos/m³"
	}
}

func (r report) hourlyChart(s allergenSpec, times []string, day string) {
	var hours [24]*float64
	peak := s.peaks[day]
	peakHour := -1
	for i, stamp := range times {
		if !strings.HasPrefix(stamp, day+"T") {
			continue
		}
		t, err := time.Parse("2006-01-02T15:04", stamp)
		v := at(s.values, i)
		if err == nil && v != nil && (hours[t.Hour()] == nil || *v > *hours[t.Hour()]) {
			hours[t.Hour()] = v
			if *v == peak && peakHour < 0 {
				peakHour = t.Hour()
			}
		}
	}
	if peak <= 0 || peakHour < 0 {
		return
	}
	fmt.Fprintln(r)
	r.line(style(cBold+cCyan, s.name), fmt.Sprintf("· Pico %.1f %s a las %02d:00", peak, s.unit(), peakHour), levelBadge(peak, s.moderate, s.high))
	const rows = 4
	blocks := []rune(" ▁▂▃▄▅▆▇█")
	step := max(1, min(3, (r.width-10)/24))
	var heights [24]int
	var colors [24]string
	for h, v := range hours {
		if v == nil || *v <= 0 {
			continue
		}
		heights[h] = max(1, int(math.Round(*v/peak*rows*8)))
		colors[h] = cGreen
		if *v >= s.high {
			colors[h] = cRed
		} else if *v >= s.moderate {
			colors[h] = cYellow
		}
	}
	for row := rows - 1; row >= 0; row-- {
		fmt.Fprintf(r, "  %6.1f │", peak*float64(row+1)/rows)
		for h, v := range hours {
			bar := " "
			if v == nil && row == 0 {
				bar = "·"
			} else if fill := heights[h] - row*8; fill > 0 {
				block := string(blocks[min(8, fill)])
				bar = style(colors[h], strings.Repeat(block, max(1, step-1)))
			}
			fmt.Fprint(r, padR(bar, step))
		}
		fmt.Fprintln(r)
	}
	fmt.Fprintln(r, "       0 └"+strings.Repeat("─", 24*step))
	fmt.Fprint(r, "          ")
	for h := 0; h < 24; h += 3 {
		fmt.Fprint(r, padR(fmt.Sprintf("%02d", h), 3*step))
	}
	fmt.Fprintln(r)
}

func (r report) outlook(specs []allergenSpec, days []string) {
	r.section("MÁXIMOS PREVISTOS")
	r.line(style(cDim, "Mañana frente a hoy: ↑ sube   ↓ baja   → igual"))
	dates := []string{"Mañana"}
	for _, d := range days[2:] {
		dates = append(dates, shortDay(d))
	}
	wide := r.width >= 64
	if wide {
		header := padR("Indicador", 17)
		for _, date := range dates {
			header += padR(date, 11)
		}
		r.line(style(cBold, strings.TrimSpace(header)))
	}
	for _, s := range specs {
		row := []string{padR(s.name, 16)}
		if !wide {
			r.line(style(cBold, s.name))
			row = nil
		}
		for i, d := range days[1:] {
			cell := "—"
			if m, ok := s.peaks[d]; ok {
				cell = fmt.Sprintf(s.fmtStr, m)
				if today, exists := s.peaks[days[0]]; i == 0 && exists {
					switch {
					case cell == fmt.Sprintf(s.fmtStr, today):
						cell += " →"
					case m > today:
						cell += " ↑"
					default:
						cell += " ↓"
					}
				}
				if m >= s.high {
					cell = style(cRed, cell)
				} else if m >= s.moderate {
					cell = style(cYellow, cell)
				}
			}
			if !wide {
				row = append(row, dates[i]+" "+cell)
			} else {
				row = append(row, padR(cell, 10))
			}
		}
		r.line(row...)
	}
}
