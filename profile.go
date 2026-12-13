package main

import (
	"fmt"
	"maps"
	"slices"
	"time"
)

type labResults struct {
	Date  string `json:"date"`
	Tests []struct {
		Name      string   `json:"name"`
		Component string   `json:"component"`
		IgE       *float64 `json:"ige"`
		Featured  bool     `json:"featured"`
	} `json:"tests"`
}

func igeClass(v float64) int {
	for i, limit := range []float64{0.35, 0.70, 3.5, 17.5, 50} {
		if v < limit {
			return i
		}
	}
	if v <= 100 {
		return 5
	}
	return 6
}

func sensitivity(class int) string {
	labels := [...]string{"Negativa", "Baja", "Moderada", "Alta", "Muy alta", "Muy alta", "Muy alta"}
	colors := [...]string{cDim, cGreen, cYellow, cBold + "\x1b[38;5;208m", cRed, cRed, cRed}
	return style(colors[class], "● "+labels[class])
}

func (r report) profile(notes map[string]string) {
	nameWidth := 16
	for _, t := range r.lab.Tests {
		nameWidth = max(nameWidth, visibleLen(t.Name))
	}
	header := padR("Alérgeno", nameWidth) + " Componente    IgE       Clase   Sensibilización"
	wide := r.width >= visibleLen(header)+2
	r.section("TU PERFIL ALÉRGICO")
	if len(r.lab.Tests) == 0 {
		r.line("Sin resultados de IgE específica en la configuración local.")
	} else {
		date, _ := time.Parse("2006-01-02", r.lab.Date)
		r.line("Analítica "+date.Format("02/01/2006"), "· IgE específica en kUA/L")
		r.line(style(cDim, "La clase indica sensibilización, no gravedad de los síntomas."))
		for _, group := range []string{"COMPONENTES", "EXTRACTOS"} {
			started := false
			for _, t := range r.lab.Tests {
				if (t.Component == "") != (group == "EXTRACTOS") {
					continue
				}
				if !started {
					r.section(group)
					if wide {
						r.line(style(cBold, header))
					}
					started = true
				}
				class := igeClass(*t.IgE)
				if !wide {
					r.line(style(cBold, t.Name), t.Component, fmt.Sprintf("%.2f kUA/L", *t.IgE))
					r.line(fmt.Sprintf("  Clase %d", class), sensitivity(class))
					continue
				}
				component := t.Component
				if component == "" {
					component = "—"
				}
				r.line(padR(t.Name, nameWidth), padR(component, 13), padR(fmt.Sprintf("%.2f", *t.IgE), 9), padR(fmt.Sprint(class), 7), sensitivity(class))
			}
		}
	}
	if len(notes) > 0 {
		r.section("NOTAS PERSONALES")
		for _, name := range slices.Sorted(maps.Keys(notes)) {
			if notes[name] != "" {
				r.line(padR(name, nameWidth), notes[name])
			}
		}
	}
}

func (r report) personalToday(day string, specs []allergenSpec) {
	date, err := time.Parse("2006-01-02", day)
	started := false
	for _, t := range r.lab.Tests {
		if !t.Featured {
			continue
		}
		if !started {
			r.section("TUS ALÉRGENOS HOY")
			if r.width >= 76 {
				r.line(style(cBold, "Alérgeno         Componente    Sensibilización   Ambiente hoy"))
			}
			started = true
		}
		ambient := "Sin datos"
		for _, s := range specs {
			if v, ok := s.peaks[day]; s.key() == t.Name && ok && s.values != nil {
				ambient = fmt.Sprintf("%s %.1f %s", levelBadge(v, s.moderate, s.high), v, s.unit())
			}
		}
		for _, s := range seasons {
			if err == nil && s.name == t.Name {
				ambient = seasonalStatus(date.Month(), s.peaks, s.active) + " *"
			}
		}
		label := sensitivity(igeClass(*t.IgE))
		if r.width < 76 {
			r.line(style(cBold, t.Name), t.Component)
			r.line("  Sensibilización:", label)
			r.line("  Ambiente:", ambient)
		} else {
			r.line(padR(t.Name, 16), padR(t.Component, 13), padR(label, 17), ambient)
		}
	}
	if started {
		r.line(style(cDim, "Máximos previstos · * Calendario de Murcia, sin medición diaria"))
		r.line(style(cDim, "La IgE no predice la gravedad. Detalles: tiempo --perfil"))
	}
}
