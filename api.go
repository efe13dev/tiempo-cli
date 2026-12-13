package main

import (
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const (
	weatherURL = "https://api.open-meteo.com/v1/forecast" +
		"?current=temperature_2m,apparent_temperature,relative_humidity_2m,precipitation,weather_code,wind_speed_10m,wind_direction_10m,wind_gusts_10m,uv_index,dew_point_2m,pressure_msl" +
		"&daily=weather_code,temperature_2m_max,temperature_2m_min,temperature_2m_mean,relative_humidity_2m_mean,dew_point_2m_mean,leaf_wetness_probability_mean,precipitation_sum,precipitation_probability_max,wind_speed_10m_max,wind_speed_10m_mean,wind_gusts_10m_max,wind_direction_10m_dominant,uv_index_max,sunrise,sunset" +
		"&hourly=temperature_2m,apparent_temperature,precipitation_probability,wind_speed_10m,uv_index" +
		"&timezone=auto&past_days=1&forecast_days=7"

	// shortcut: CAMS europeo publica polen a ~4 días vista y calidad del aire a ~5 días, los días sin datos muestran "—".
	airURL = "https://air-quality-api.open-meteo.com/v1/air-quality" +
		"?current=european_aqi,pm10,pm2_5,nitrogen_dioxide,ozone,dust" +
		"&hourly=european_aqi,pm10,dust,olive_pollen,grass_pollen,mugwort_pollen,ragweed_pollen,birch_pollen,alder_pollen" +
		"&timezone=auto&forecast_days=7"
	avisosURL = "https://www.aemet.es/documentos_d/eltiempo/prediccion/avisos/rss/CAP_AFAC73_RSS.xml"
)

type WeatherResp struct {
	Hourly struct {
		Time     []string   `json:"time"`
		Temp     []*float64 `json:"temperature_2m"`
		Apparent []*float64 `json:"apparent_temperature"`
		Rain     []*int     `json:"precipitation_probability"`
		Wind     []*float64 `json:"wind_speed_10m"`
		UV       []*float64 `json:"uv_index"`
	} `json:"hourly"`
	Current struct {
		Time          string   `json:"time"`
		Dew           *float64 `json:"dew_point_2m"`
		Pressure      *float64 `json:"pressure_msl"`
		Temp          *float64 `json:"temperature_2m"`
		Apparent      *float64 `json:"apparent_temperature"`
		Humidity      *int     `json:"relative_humidity_2m"`
		Precipitation *float64 `json:"precipitation"`
		WeatherCode   *int     `json:"weather_code"`
		WindSpeed     *float64 `json:"wind_speed_10m"`
		WindDir       *int     `json:"wind_direction_10m"`
		WindGusts     *float64 `json:"wind_gusts_10m"`
		UVIndex       *float64 `json:"uv_index"`
	} `json:"current"`
	Daily struct {
		Time            []string   `json:"time"`
		Code            []*int     `json:"weather_code"`
		TempMax         []*float64 `json:"temperature_2m_max"`
		TempMin         []*float64 `json:"temperature_2m_min"`
		TempMean        []*float64 `json:"temperature_2m_mean"`
		HumidityMean    []*float64 `json:"relative_humidity_2m_mean"`
		DewPointMean    []*float64 `json:"dew_point_2m_mean"`
		LeafWetnessMean []*float64 `json:"leaf_wetness_probability_mean"`
		PrecipSum       []*float64 `json:"precipitation_sum"`
		PrecipProb      []*int     `json:"precipitation_probability_max"`
		WindMax         []*float64 `json:"wind_speed_10m_max"`
		WindMean        []*float64 `json:"wind_speed_10m_mean"`
		GustsMax        []*float64 `json:"wind_gusts_10m_max"`
		WindDir         []*int     `json:"wind_direction_10m_dominant"`
		UVMax           []*float64 `json:"uv_index_max"`
		Sunrise         []string   `json:"sunrise"`
		Sunset          []string   `json:"sunset"`
	} `json:"daily"`
}

type AirResp struct {
	Current struct {
		AQI   *float64 `json:"european_aqi"`
		PM10  *float64 `json:"pm10"`
		PM25  *float64 `json:"pm2_5"`
		NO2   *float64 `json:"nitrogen_dioxide"`
		Ozone *float64 `json:"ozone"`
		Dust  *float64 `json:"dust"`
	} `json:"current"`
	Hourly struct {
		Time    []string   `json:"time"`
		AQI     []*float64 `json:"european_aqi"`
		PM10    []*float64 `json:"pm10"`
		Dust    []*float64 `json:"dust"`
		Olive   []*float64 `json:"olive_pollen"`
		Grass   []*float64 `json:"grass_pollen"`
		Mugwort []*float64 `json:"mugwort_pollen"`
		Ragweed []*float64 `json:"ragweed_pollen"`
		Birch   []*float64 `json:"birch_pollen"`
		Alder   []*float64 `json:"alder_pollen"`
	} `json:"hourly"`
}

type bulletins struct {
	Titles []string `xml:"channel>item>title"`
	Date   string   `xml:"channel>pubDate"`
}

func fetch(client *http.Client, url string, dst any) error {
	decode := json.Unmarshal
	if url == avisosURL {
		decode = xml.Unmarshal
	}
	dir, err := os.UserCacheDir()
	path := ""
	if err == nil {
		dir = filepath.Join(dir, "tiempo")
		path = filepath.Join(dir, fmt.Sprintf("%x", sha256.Sum256([]byte(url))))
		// No reutilizar el día anterior al cambiar de cuarto de hora.
		if st, e := os.Stat(path); e == nil && st.ModTime().Unix()/900 == time.Now().Unix()/900 {
			if b, e := os.ReadFile(path); e == nil && decode(b, dst) == nil {
				return nil
			}
		}
	}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if err = decode(b, dst); err != nil {
		return err
	}
	if path != "" && os.MkdirAll(dir, 0700) == nil {
		if f, e := os.CreateTemp(dir, ".consulta-"); e == nil {
			defer os.Remove(f.Name())
			_, e = f.Write(b)
			if f.Close() == nil && e == nil {
				os.Rename(f.Name(), path)
			}
		}
	}
	return nil
}
