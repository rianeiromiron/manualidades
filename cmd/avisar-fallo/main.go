// avisar-fallo envía un correo cuando falla una tarea del servidor (hoy, el
// respaldo). Lo lanza systemd (deploy/manualidades-aviso.service) y usa el
// correo ya configurado en la tienda (smtp.json), sin claves propias.
//
// Se ejecuta en la carpeta de la app, donde está smtp.json. El aviso va a
// AVISO_CORREO o, si no está definida, a los correos de aviso de la tienda.
// Con -prueba manda un correo de prueba en lugar de la alerta.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"manualidades/internal/correo"
)

func main() {
	prueba := flag.Bool("prueba", false, "enviar un correo de prueba en lugar de la alerta")
	flag.Parse()

	cfg, err := correo.Load()
	if err != nil {
		log.Fatalf("aviso: %v", err)
	}
	para := cfg.Destinatarios
	if p := strings.TrimSpace(os.Getenv("AVISO_CORREO")); p != "" {
		para = []string{p}
	}
	if len(para) == 0 {
		log.Fatal("aviso: no hay a quién avisar (AVISO_CORREO o correos de aviso de la tienda)")
	}

	equipo, _ := os.Hostname()
	// Guatemala es UTC-6 todo el año.
	hora := time.Now().In(time.FixedZone("Guatemala", -6*60*60)).Format("02/01/2006 15:04")

	asunto := "ALERTA: falló el respaldo de Manualidades"
	texto := fmt.Sprintf(`Falló el respaldo de Manualidades.

Servidor: %s
Hora:     %s (Guatemala)

Qué revisar en el servidor:
  sudo journalctl -u manualidades-respaldo -n 40 --no-pager

Si dice que el repositorio está bloqueado ("already locked") y no hay ningún
restic corriendo, hay que quitar el bloqueo con "restic unlock".

Después, repetir el respaldo:
  sudo systemctl start manualidades-respaldo.service`, equipo, hora)

	if *prueba {
		asunto = "PRUEBA: aviso de respaldo de Manualidades"
		texto = fmt.Sprintf(`Esto es una prueba: no ha fallado ningún respaldo.

Enviado desde: %s
Hora:          %s (Guatemala)

Si el respaldo llega a fallar, recibirás un correo como este con el asunto
"ALERTA".`, equipo, hora)
	}

	if err := correo.Enviar(cfg, correo.Mensaje{Para: para, Asunto: asunto, Texto: texto}); err != nil {
		log.Fatalf("aviso: %v", err)
	}
	log.Printf("aviso: correo enviado a %s", strings.Join(para, ", "))
}
