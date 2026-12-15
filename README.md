# Nintendo Switch 2 Album Manager

Organizador local de capturas y videos para álbumes de **Nintendo Switch 2** copiados desde la tarjeta microSD, con generador de galería HTML estática en subcarpetas separadas (`Galeria`).

---

## ¿Qué hace este programa?

1. **Reconoce el formato real de la tarjeta SD de Switch y Switch 2**:
   - Lee archivos con el patrón `YYYYMMDDHHMMSSII-<GameID_32_HEX>[L].jpg` y `.mp4` (por ejemplo, `2026111713323000-C7AB5EB5BC593814C18959860F3600AEL.mp4`), **conservando siempre sus nombres originales**.
   - Normaliza los *Game IDs* con o sin la `L` final para unificar capturas de juegos de Switch 1 y Switch 2 bajo una misma carpeta.
2. **Organiza todo directamente en tu carpeta `Album` (*in-place*)**:
   - Separa automáticamente imágenes y videos en `<Juego>\Fotos` y `<Juego>\Videos`.
   - Clasifica capturas que estén en `No Clasificado`, sueltas en la raíz de un juego o en carpetas crudas de fecha (`YYYY\MM\DD`) copiadas de la microSD.
   - Respeta los nombres de carpeta que ya creaste manualmente (por ejemplo, `Mario and Sonic Tokyo 2020`) y consulta la base embebida `game_ids.json` + tus reglas en `config.toml`.
   - Elimina duplicados idénticos (comparando tamaño y SHA-1) y limpia carpetas vacías.
3. **Genera una galería HTML separada y portátil (`Galeria`)**:
   - Guarda `index.html`, miniaturas `*.thumb.jpg`, metadatos `*.metadata.json` y portadas `cover.*` exclusivamente dentro de `Album\Galeria` y `Album\<Juego>\Galeria`.
   - Tus carpetas `Fotos` y `Videos` permanecen **100 % limpias**.
   - Usa rutas relativas para que puedas abrir `Album\Galeria\index.html` con doble clic en tu navegador o subir toda la carpeta `Album` a un hosting estático.
4. **Actualiza todas tus portadas (`cover.png`) de golpe**:
   - Con `reload-covers`, puedes colocar o reemplazar `cover.png` (o `.jpg`, `.jpeg`, `.webp`) directamente en las carpetas `Galeria` de los juegos que quieras y regenerar los HTML al instante, sin volver a procesar miniaturas.

---

## Estructura resultante

```text
Album/
├── Galeria/
│   └── index.html                  # Índice general con todos tus juegos
├── Xenoblade Chronicles 2/
│   ├── Fotos/
│   │   └── 2026081421245900-71C5CA031243C6E610F4DA12353CB73BL.jpg
│   ├── Videos/
│   │   └── 2026101112010300-71C5CA031243C6E610F4DA12353CB73BL.mp4
│   └── Galeria/
│       ├── index.html              # Galería del juego (con filtro Fotos/Clips y orden)
│       ├── cover.png               # Portada del juego (opcional)
│       ├── 2026081421245900-71C5CA031243C6E610F4DA12353CB73BL.jpg.thumb.jpg
│       ├── 2026101112010300-71C5CA031243C6E610F4DA12353CB73BL.mp4.thumb.jpg
│       └── 2026101112010300-71C5CA031243C6E610F4DA12353CB73BL.mp4.metadata.json
└── No Clasificado/                 # Solo si aparece algún GameID nuevo sin registrar
    ├── Fotos/
    └── Videos/
```

---

## Requisitos

- **Compilación desde código fuente** (si quieres generar el `.exe` por tu cuenta): [Go 1.24+](https://go.dev/).
- **Opcionales (recomendados para videos `.mp4`)**:
  - `ffmpeg`: genera miniaturas para los clips de video.
  - `ffprobe`: muestra la duración de cada clip en la galería.
  - En Windows puedes instalar ambos fácilmente con `winget install yt-dlp.FFmpeg`.

---

## Instalación y configuración inicial

### 1. Compilar el ejecutable

```powershell
go build -o build\games-screenshot-manager.exe ./cmd/games-screenshot-manager
```

### 2. Preparar tu `Album` y `config.toml`

1. Copia manualmente el contenido de la tarjeta microSD (`Nintendo\Album`) a la carpeta donde quieras mantener tu colección (por ejemplo, `E:\Consolas\Nintendo Switch 2\Album`). El programa **nunca** copia desde la SD directamente.
2. Copia `config.example.toml` como `config.toml` junto al ejecutable (o en la carpeta desde donde ejecutas los comandos).
   - Si no pasas `-config`, el programa busca `config.toml` automáticamente en:
     1. El directorio actual (`.\config.toml`).
     2. La carpeta donde está el `.exe`.
     3. `%APPDATA%\games-screenshot-manager\config.toml` (en Windows).
3. Edita `album_path` en `config.toml`:

```toml
album_path = "E:/Consolas/Nintendo Switch 2/Album"
unclassified_folder = "No Clasificado"
ignored_folders = []

[games]
# Si algún día aparece un juego nuevo sin clasificar, añade su ID de 32 caracteres aquí:
# "A119678D05321755894AC7E1CF232539" = "Nombre del Juego"

[gallery]
create = true
folder_name = "Galeria"
site_title = "Nintendo Switch 2 Album"
show_video_duration = true
auto_cover = false
```

---

## Guía de uso paso a paso

### 1. Verificar tu configuración (`doctor`)

Comprueba rutas, `ffmpeg`/`ffprobe`, cantidad de capturas pendientes y posibles Game IDs desconocidos **sin modificar ningún archivo**:

```powershell
.\build\games-screenshot-manager.exe doctor
```

### 2. Previsualizar cambios (`-dry-run`)

Muestra exactamente qué archivos se moverían o migrarían sin tocar el disco:

```powershell
.\build\games-screenshot-manager.exe -dry-run
```

### 3. Organizar el álbum y generar la galería

Ejecuta el programa normalmente para mover todas las capturas a `<Juego>\Fotos` y `<Juego>\Videos`, generar las miniaturas faltantes y construir los archivos `index.html` dentro de `Galeria`:

```powershell
.\build\games-screenshot-manager.exe
```

*(Si tienes `config.toml` en otra ubicación, pasa `-config "C:\ruta\config.toml"` en cualquiera de los comandos).*

### 4. Abrir la galería

Abre `E:\Consolas\Nintendo Switch 2\Album\Galeria\index.html` directamente en tu navegador (doble clic).  
Dentro de cada juego podrás filtrar entre **All**, **Screenshots** y **Clips**, ordenar cronológicamente y abrir fotos o videos en pantalla completa (lightbox con soporte de teclado y gestos táctiles).

---

## Gestión de portadas (`cover.png`)

Si un juego no tiene archivo `cover.*`, la galería usará automáticamente la miniatura de su captura más reciente para que nunca haya imágenes rotas.

### Opción recomendada: Recargar todas las portadas de golpe (`reload-covers`)

Cada vez que agregues o cambies manualmente `cover.png` (o `.jpg`, `.jpeg`, `.webp`) dentro de `Album\<Juego>\Galeria\cover.png` (o incluso si dejaste `cover.png` en la raíz `Album\<Juego>\cover.png`):

```powershell
.\build\games-screenshot-manager.exe reload-covers
```

*(También funciona como bandera: `.\build\games-screenshot-manager.exe -reload-covers`).*

¿Qué hace `reload-covers`?
- Revisa todas las carpetas de juegos en tu `album_path`.
- Detecta cada `Galeria\cover.*` existente (y si dejaste un `cover.*` suelto en la raíz del juego, lo mueve a `Galeria\`).
- Aplica portadas configuradas en `covers_path`, `[gallery.covers]` o `default_cover` en los juegos que todavía no tengan portada (o en todos si agregas `-overwrite`).
- Regenera los `index.html` en segundos **sin regenerar miniaturas**, añadiendo un parámetro `?v=<timestamp>` a las URLs para que el navegador muestre la portada nueva al instante sin problemas de caché.
- Te informa al final qué juegos aún usan miniatura de vista previa por no tener portada personalizada.

### Opción alternativa: Carpeta central de portadas (`covers_path`)

En `config.toml`, puedes apuntar `covers_path` a una carpeta con archivos llamados `<Nombre del Juego>.png` o `<GameID>.png` (soporta `.png`, `.jpg`, `.jpeg`, `.webp`). Al ejecutar el programa o `reload-covers`, copiará automáticamente las portadas faltantes sin sobrescribir las existentes (usa `-overwrite` si quieres forzar el reemplazo desde la configuración).

### Opción por comando individual (`cover`)

Para asignar o reemplazar una portada puntual desde otra ubicación:

```powershell
# Agrega la portada solo si no existe ninguna en Galeria\
.\build\games-screenshot-manager.exe cover "Xenoblade Chronicles 2" "C:\Descargas\xc2.png"

# Reemplaza una portada existente
.\build\games-screenshot-manager.exe cover -overwrite "Xenoblade Chronicles 2" "C:\Descargas\xc2_nueva.png"
```

---

## Cómo actualizar la galería cuando agregas, borras o renombras juegos/capturas

El programa es **incremental**: no vuelve a generar miniaturas ni metadatos que ya existen, así que actualizar una galería existente tarda una fracción de segundo para los juegos sin cambios.

Puedes ejecutar:

```powershell
.\build\games-screenshot-manager.exe update
```

*(También funciona con `.\build\games-screenshot-manager.exe -update` o ejecutando `.\build\games-screenshot-manager.exe` directamente).*

Qué ocurre en cada caso:

- **Si agregas nuevas fotos o videos** (en `No Clasificado`, en `YYYY\MM\DD` o dentro de `<Juego>\Fotos` / `<Juego>\Videos`): los organiza en su carpeta correspondiente y **solo genera miniaturas y duración para los archivos nuevos**; todo lo demás se reutiliza al instante.
- **Si borras fotos, videos o la carpeta completa de un juego**:
  - Elimina la entrada del juego en `Album\Galeria\index.html` si borraste la carpeta o si ya no quedan capturas.
  - Limpia automáticamente los archivos `.thumb.jpg` y `.metadata.json` huérfanos dentro de `<Juego>\Galeria\` (y los `index.html` obsoletos si vaciaste un juego).
- **Si cambias el nombre de la carpeta de un juego** (en el Explorador de Windows o mediante `[games]` en `config.toml`):
  - Si la renombraste manualmente en `Album`, el programa respeta el nuevo nombre, conserva todas sus miniaturas y su `cover.png` sin regenerar nada, y actualiza el título y los enlaces en los `index.html`.
  - Si cambiaste el nombre en `[games]` dentro de `config.toml`, mueve las capturas, sus miniaturas, metadatos y `cover.*` a la nueva carpeta y limpia la anterior.

---

## Cómo importar un volcado crudo de la microSD (`Nintendo\Album`) y solo ordenar primero (`sort`)

Si copias la carpeta `Nintendo\Album` (o sus carpetas `2025`, `2026`, etc.) directamente desde tu microSD y la pegas dentro de `E:\Consolas\Nintendo Switch 2\Album`:

- El programa detecta automáticamente las carpetas `Nintendo\Album\YYYY\MM\DD` o `Album\YYYY\MM\DD` o `YYYY\MM\DD`.
- Clasifica cada captura y video en `<Juego>\Fotos` y `<Juego>\Videos`.
- Si una foto o video ya existía en tu colección (por ejemplo, si no borraste capturas antiguas de la microSD), **elimina el duplicado de la carpeta temporal automáticamente** en lugar de duplicarlo.
- Limpia al final las carpetas vacías `Nintendo`, `Album` y `YYYY\MM\DD`.

Si quieres **solo ordenar las fotos y videos primero** sin tocar ni actualizar todavía la galería HTML, ejecuta:

```powershell
# Previsualizar qué se movería o deduplicaría
.\build\games-screenshot-manager.exe sort -dry-run

# Solo ordenar los archivos (sin actualizar la galería)
.\build\games-screenshot-manager.exe sort
```

*(También puedes usar `organize` o la bandera `-only-organize`)*.

Cuando ya estés conforme con el orden de tus carpetas, actualiza la galería con:

```powershell
.\build\games-screenshot-manager.exe update
```

---

## Otros comandos útiles

| Comando | Descripción |
| --- | --- |
| `.\build\games-screenshot-manager.exe refresh-html` | Regenera al instante solo los `index.html` (ideal tras editar `FooterText`, `RepoURL`, `RepoName` o el título en `config.toml`) sin tocar miniaturas ni ordenar archivos. |
| `.\build\games-screenshot-manager.exe rebuild-html` | Borra todos los `index.html` existentes y los vuelve a generar desde cero (ideal tras actualizaciones completas de la interfaz) **sin** borrar `.thumb.jpg`, `.metadata.json`, `cover.*` ni tus fotos o videos. |
| `.\build\games-screenshot-manager.exe sort` | Solo ordena y deduplica capturas (ideal tras pegar `Nintendo\Album` de la microSD) sin tocar la galería. |
| `.\build\games-screenshot-manager.exe sort -dry-run` | Simula `sort` sin mover ni borrar archivos. |
| `.\build\games-screenshot-manager.exe update` | Organiza cambios nuevos y actualiza la galería de forma incremental. |
| `.\build\games-screenshot-manager.exe update -dry-run` | Previsualiza una actualización incremental sin modificar archivos. |
| `.\build\games-screenshot-manager.exe -only-build-gallery` | Omite la organización de archivos y solo actualiza la galería (miniaturas nuevas, huérfanos y HTML). |
| `.\build\games-screenshot-manager.exe reload-covers -dry-run` | Simula la recarga de portadas sin modificar archivos. |
| `.\build\games-screenshot-manager.exe -log debug` | Muestra logs detallados paso a paso. |

### Personalizar el pie de página (`[gallery.context]`)

En `config.toml` puedes editar el texto y el enlace del repositorio en `[gallery.context]` y aplicar el cambio al instante con `refresh-html`:

```toml
[gallery.context]
Title = "Nintendo Switch 2 Album"
FooterText = "Álbum de Kiaraoki de su Nintendo Switch 2"
RepoURL = "https://github.com/kiaraoki/switch2-screenshot-manager"
RepoName = "Switch 2 Screenshot Manager"
```

```powershell
.\build\games-screenshot-manager.exe refresh-html
```

### Reconstruir por completo los HTML tras actualizar la interfaz

Si actualizas el programa con una nueva versión de la plantilla visual, puedes borrar todos los `index.html` existentes y volverlos a generar desde cero sin recalcular miniaturas (`.thumb.jpg`) ni metadatos (`.metadata.json`):

```powershell
# Previsualizar qué archivos index.html se borrarían
.\build\games-screenshot-manager.exe rebuild-html -dry-run

# Borrar los index.html actuales y regenerarlos con el nuevo diseño
.\build\games-screenshot-manager.exe rebuild-html
```

*(También puedes usar la bandera `-rebuild-html`)*.

---

## Qué hacer si aparece un Game ID desconocido en el futuro

Cuando salga un juego nuevo de Nintendo Switch 2 cuyo ID aún no esté en `game_ids.json`:

1. El programa dejará sus capturas ordenadas en `No Clasificado\Fotos` y `No Clasificado\Videos` y te mostrará el Game ID de 32 caracteres en consola (o en `doctor`).
2. Puedes resolverlo de tres maneras:
   - Agregar `"<GAME_ID>" = "<Nombre del Juego>"` en la sección `[games]` de tu `config.toml`.
   - O crear la carpeta `Album\<Nombre del Juego>\Fotos` y mover una captura allí (el programa aprenderá ese nombre automáticamente para el resto).
   - O añadirlo a `game_ids.json` y recompilar.
3. Vuelve a ejecutar `games-screenshot-manager.exe` y todas las capturas restantes de ese juego se moverán automáticamente.
