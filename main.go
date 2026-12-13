package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type config struct {
	Name      string            `json:"name"`
	Latitude  *float64          `json:"latitude"`
	Longitude *float64          `json:"longitude"`
	Profile   map[string]string `json:"profile"`
	Lab       labResults        `json:"lab"`
}

func loadConfig(path string) (config, error) {
	var cfg config
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		lat, lon := 37.7710, -1.5002
		return config{Name: "TOTANA (Murcia)", Latitude: &lat, Longitude: &lon}, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	if cfg.Latitude == nil || cfg.Longitude == nil ||
		math.Abs(*cfg.Latitude) > 90 || math.Abs(*cfg.Longitude) > 180 {
		return cfg, fmt.Errorf("latitude y longitude son obligatorias y deben estar en [-90, 90] y [-180, 180]")
	}
	cfg.Name = strings.TrimSpace(cfg.Name)
	if cfg.Name == "" {
		cfg.Name = fmt.Sprintf("%.4f, %.4f", *cfg.Latitude, *cfg.Longitude)
	}
	if len(cfg.Lab.Tests) > 0 {
		if _, err := time.Parse("2006-01-02", cfg.Lab.Date); err != nil {
			return cfg, fmt.Errorf("lab.date debe tener formato AAAA-MM-DD")
		}
		for i, t := range cfg.Lab.Tests {
			if strings.TrimSpace(t.Name) == "" || t.IgE == nil || *t.IgE < 0 {
				return cfg, fmt.Errorf("lab.tests[%d] requiere name e ige no negativa", i)
			}
		}
	}
	return cfg, nil
}

func terminalSize(out *os.File) (width int, tty bool) {
	info, err := out.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 || os.Getenv("TERM") == "dumb" {
		return 80, false
	}
	cols, _ := exec.Command("tput", "cols").Output()
	if width, _ := strconv.Atoi(strings.TrimSpace(string(cols))); width > 0 {
		return width, true
	}
	return 80, true
}

func main() {
	var mode string
	views := []struct{ key, description string }{
		{"hoy", "Resumen y avisos de hoy"},
		{"horas", "Próximas 12 horas"},
		{"semana", "Previsión de 7 días"},
		{"polen", "Polen, partículas y gráficas"},
		{"aire", "Calidad del aire"},
		{"perfil", "IgE y notas personales"},
		{"compacto", "Resumen en una línea"},
		{"json", "Tiempo y aire en JSON"},
	}
	flag.Usage = func() {
		out := flag.CommandLine.Output()
		width, tty := terminalSize(os.Stderr)
		noColor = noColor || !tty
		r := report{Writer: out, width: width}
		r.section("TIEMPO · AYUDA")
		r.line(style(cBold, padR("tiempo", 16)), "Informe completo")
		r.line(style(cBold, "tiempo")+style(cGreen, " [opción] "), "Ejemplo: tiempo --hoy")
		r.section("OPCIONES · elige una")
		for _, view := range views {
			r.line(style(cGreen, padR("--"+view.key, 13)), view.description)
		}
		r.line(style(cGreen, padR("-h, --help", 13)), "Mostrar esta ayuda")
		r.section("VISOR · solo al ejecutar tiempo sin opciones")
		r.line(style(cBold, "↑ ↓"), "Desplazarse   ", style(cBold, "Espacio"), "Avanzar página")
		r.line(style(cBold, "g  "), "Ir al inicio  ", style(cBold, "q      "), "Salir")
	}
	for _, view := range views {
		flag.BoolFunc(view.key, view.description, func(string) error {
			if mode != "" {
				return fmt.Errorf("elige una sola vista")
			}
			mode = view.key
			return nil
		})
	}
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error localizando la configuración: %v\n", err)
		os.Exit(1)
	}
	cfg, err := loadConfig(filepath.Join(dir, "tiempo", "config.json"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error leyendo config.json: %v\n", err)
		os.Exit(1)
	}
	width, tty := terminalSize(os.Stdout)
	noColor = noColor || !tty
	var buf bytes.Buffer
	r := report{Writer: &buf, width: width, mode: mode, lab: cfg.Lab}
	if mode == "perfil" {
		r.profile(cfg.Profile)
		buf.WriteTo(os.Stdout)
		return
	}
	coords := fmt.Sprintf("&latitude=%g&longitude=%g", *cfg.Latitude, *cfg.Longitude)
	client := &http.Client{Timeout: 10 * time.Second}
	var (
		w    WeatherResp
		a    AirResp
		wErr error
		aErr error
		wg   sync.WaitGroup
	)
	if mode == "" || mode == "hoy" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if fetch(&http.Client{Timeout: 3 * time.Second}, avisosURL, &r.feed) != nil {
				r.feed = bulletins{}
			}
		}()
	}
	wg.Add(2)
	go func() {
		defer wg.Done()
		wErr = fetch(client, weatherURL+coords, &w)
	}()
	go func() {
		defer wg.Done()
		aErr = fetch(client, airURL+coords, &a)
	}()
	wg.Wait()

	if wErr != nil {
		fmt.Fprintf(os.Stderr, "Error obteniendo meteorología: %v\n", wErr)
		os.Exit(1)
	}
	if len(w.Current.Time) < 16 {
		fmt.Fprintln(os.Stderr, "Meteorología incompleta: sin hora de consulta")
		os.Exit(1)
	}
	if aErr != nil {
		a = AirResp{}
	}
	if mode == "json" {
		if aErr != nil {
			fmt.Fprintln(os.Stderr, "Sin datos de calidad del aire")
		}
		if err := json.NewEncoder(os.Stdout).Encode(map[string]any{"weather": w, "air": a}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if aErr != nil && mode != "compacto" {
		r.line(style(cYellow, "Aviso: sin datos de calidad del aire/alérgenos"))
	}
	r.render(w, a, cfg.Name, cfg.Profile)
	if tty && mode == "" {
		pager := exec.Command("less", "-R", "-+F", "+g", "-Ps↑ ↓  Desplazar   ·   q  Salir")
		pager.Stdin = bytes.NewReader(buf.Bytes())
		pager.Stdout, pager.Stderr = os.Stdout, os.Stderr
		if pager.Run() == nil {
			return
		}
	}
	buf.WriteTo(os.Stdout)
}
