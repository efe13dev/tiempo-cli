# Tiempo CLI

`tiempo` reúne la previsión meteorológica, el polen y la calidad del aire en la terminal. Funciona sin configuración: por defecto consulta el centro de Totana (Murcia).

## Qué muestra

- **Hoy, próximas 12 horas y semana:** sensación térmica, lluvia, viento, UV, presión, rocío, luz solar y comparación de máximas con ayer y mañana.
- **Calidad del aire:** índice europeo de calidad del aire (EAQI), partículas PM2.5 y PM10, polvo, ozono y dióxido de nitrógeno.
- **Polen y partículas:** valor actual, hora del máximo de hoy, tendencia para mañana y máximos de hasta cinco días. `tiempo --polen` añade gráficas horarias con escala propia y colores por nivel. Un punto en la base indica que falta el dato de esa hora.
- **Perfil opcional:** compara la sensibilización de los alérgenos destacados con la previsión ambiental o el calendario estacional. `tiempo --perfil` separa componentes y extractos y funciona sin conexión.
- **Moho:** índice de 0 a 100 que estima si el tiempo favorece el moho. No mide esporas.

## Instalación

Necesitas Go 1.23 o posterior y conexión a internet para consultar las previsiones. No hay dependencias externas de Go.

```sh
git clone https://github.com/efe13dev/tiempo-cli.git
cd tiempo-cli
go install -ldflags="-s -w" .
tiempo --help
```

El directorio de binarios de Go debe estar en el `PATH`. Si prefieres probar la aplicación sin instalarla, ejecuta `go run .` desde la carpeta del proyecto. Para generar un binario local:

```sh
go build -ldflags="-s -w" -o tiempo .
./tiempo
```

## Uso

```sh
tiempo             # Informe completo
tiempo --help      # Lista de opciones y navegación (también -h)
tiempo --hoy       # Resumen, avisos regionales y horas favorables
tiempo --horas     # Próximas 12 horas
tiempo --polen     # Alérgenos y gráficas horarias
tiempo --perfil    # IgE específica, clases y notas personales, sin conexión
tiempo --aire      # Calidad del aire
tiempo --semana    # Previsión diaria
tiempo --compacto  # Una línea
tiempo --json      # Series de Open-Meteo (weather incluye ayer), sin notas
```

Solo `tiempo` sin opciones abre el visor `less` si está instalado. Usa las flechas para desplazarte, `Espacio` para avanzar una página, `g` para volver al inicio y `q` para salir. `NO_COLOR=1 tiempo` desactiva el color. Al redirigir el informe no se abre el visor ni se añaden colores.

## Configuración local

En Linux, la app lee `~/.config/tiempo/config.json`. Si tienes definida la variable `XDG_CONFIG_HOME`, usa `$XDG_CONFIG_HOME/tiempo/config.json`. El archivo es opcional.

Usa [config.example.json](config.example.json) como plantilla para tu archivo local:

- `name`: nombre opcional que se muestra en el encabezado (por ejemplo, `"Madrid"`). Si se omite o queda vacío, se muestran las coordenadas configuradas.
- `latitude` y `longitude`: coordenadas en grados decimales. Si creas el archivo, indica ambas.
- `profile`: notas opcionales por nombre de la tabla (para potencial de moho, usa `Moho`). Por ejemplo, `"profile": {"Olivo": "nota de ejemplo"}`. Las claves destacan filas, activan avisos de nivel alto para mañana y ponderan las horas favorables. El texto de las notas no cambia los umbrales.
- `lab`: analítica opcional. Usa IgE específica en kUA/L, no IgE total. Omite `component` para extractos. `featured` incluye la fila en `tiempo` y `--hoy`, en el orden configurado. El nivel ambiental se refiere al grupo de polen, no a la proteína.

Ejemplo ficticio de configuración con perfil:

```json
{
  "name": "Totana",
  "latitude": 37.771,
  "longitude": -1.5002,
  "profile": {"Olivo": "Nota de ejemplo"},
  "lab": {
    "date": "2024-01-01",
    "tests": [
      {"name": "Olivo", "component": "Ejemplo", "ige": 1.2, "featured": true}
    ]
  }
}
```

### Privacidad e interpretación

`--perfil` muestra las clases orientativas 0 a 6 (cortes en 0,35; 0,70; 3,5; 17,5; 50 y por encima de 100 kUA/L). Comprueba los intervalos de tu laboratorio. No indican la gravedad de los síntomas ni se usan para calcular la exposición. Con analítica, las notas y los valores de IgE se muestran solo en `--perfil`. El resumen diario sí muestra la sensibilización destacada, también si rediriges la salida. `--json` no incluye el perfil.

Las coordenadas se envían a Open-Meteo para hacer la consulta. El nombre y las notas solo se leen y muestran localmente. Si incluyes datos sensibles, mantén el archivo fuera de Git, dale permisos `600` y evita compartir capturas que los muestren.

## Fuentes y límites

Los pronósticos provienen de [Open-Meteo](https://open-meteo.com/). Los datos de polen y calidad del aire se basan en [CAMS](https://open-meteo.com/en/docs/air-quality-api) y su cobertura no siempre abarca los siete días. La tabla usa `—` para los valores diarios que no están disponibles. Si falla la consulta de calidad del aire, la app avisa y sigue mostrando el tiempo.

Open-Meteo calcula la zona horaria de las coordenadas. El calendario REAREMUR y el [boletín de AEMET](https://www.aemet.es/es/eltiempo/prediccion/avisos?k=mur) son siempre de la Región de Murcia, no del municipio indicado. Consulta AEMET para comprobar zonas y vigencia.

Las horas favorables son orientativas, no recomendaciones médicas. Se comparan horas de hoy entre las 07 y las 22 h con EAQI ≤40, polvo <25 µg/m³, probabilidad de lluvia <40 % y viento ≤30 km/h. Se penalizan las concentraciones del perfil con datos horarios y se excluyen niveles altos o sin datos. Para pasear y hacer deporte se valora también la sensación térmica y el UV. El moho y el calendario no tienen resolución horaria y no se usan en este cálculo.

Las respuestas se reutilizan durante el mismo cuarto de hora. La caché local (`$XDG_CACHE_HOME/tiempo` o `~/.cache/tiempo` en Linux) puede contener coordenadas de la cuadrícula meteorológica, no las notas del perfil. Los archivos se reemplazan en la siguiente consulta de la misma ubicación; no se guarda un histórico.

## Pruebas

```sh
go test ./...
go vet ./...
```
