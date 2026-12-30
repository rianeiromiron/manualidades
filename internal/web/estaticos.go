package web

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
)

// dirEstaticos es la carpeta que el router publica en /static/.
const dirEstaticos = "web/static"

// estatico devuelve la dirección de un archivo de web/static con la huella de su
// contenido (/static/js/x.js?v=1a2b3c4d5e). Cloudflare y los navegadores guardan
// los archivos varias horas aunque el servidor pida revalidar: al cambiar el
// contenido cambia la dirección y se descarga el nuevo de inmediato. Si el
// archivo no se puede leer, la dirección va sin huella.
func estatico(ruta string) string {
	contenido, err := os.ReadFile(filepath.Join(dirEstaticos, filepath.FromSlash(ruta)))
	if err != nil {
		return "/static/" + ruta
	}
	suma := sha256.Sum256(contenido)
	return "/static/" + ruta + "?v=" + hex.EncodeToString(suma[:5])
}
