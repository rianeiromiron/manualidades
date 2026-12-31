package e2e

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
)

// Tres piezas de color sobre fondo claro con luz dispareja, más un trazo fino
// como el precio escrito a mano, que no debe contar como pieza.
func fotoDeVarios(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1200, 900))
	for y := 0; y < 900; y++ {
		for x := 0; x < 1200; x++ {
			v := uint8(235 - x*40/1200)
			img.Set(x, y, color.RGBA{v, v, v, 255})
		}
	}
	pintar := func(r image.Rectangle, c color.RGBA) {
		draw.Draw(img, r, image.NewUniform(c), image.Point{}, draw.Src)
	}
	pintar(image.Rect(100, 100, 450, 350), color.RGBA{180, 30, 40, 255})
	pintar(image.Rect(700, 120, 1050, 370), color.RGBA{30, 60, 170, 255})
	pintar(image.Rect(400, 500, 750, 750), color.RGBA{30, 130, 60, 255})
	pintar(image.Rect(950, 700, 956, 790), color.RGBA{20, 20, 20, 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	ruta := filepath.Join(t.TempDir(), "varios.png")
	if err := os.WriteFile(ruta, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return ruta
}

func TestNavegadorSepararFotoDeVarios(t *testing.T) {
	e, _ := entornoColores(t)
	n := nuevoNavegador(t)
	n.aceptar.Store(true)
	captura := func(nombre string) {
		dir := os.Getenv("E2E_CAPTURAS")
		if dir == "" {
			return
		}
		var b []byte
		n.correr(t, chromedp.Sleep(300*time.Millisecond), chromedp.FullScreenshot(&b, 100))
		os.WriteFile(filepath.Join(dir, nombre+".png"), b, 0o644)
	}
	recortes := func(cuantos string) {
		n.espera(t, cuantos+" recortes", `document.querySelectorAll('.sep-bloque:not(.aceptado) .sep-recortes canvas').length === `+cuantos)
	}
	// Arrastra sobre la foto; las posiciones van de 0 a 1.
	arrastrar := func(x0, y0, x1, y1 float64) {
		var m struct{ X, Y, W, H float64 }
		n.js(t, `(function(){var c=document.querySelector('.sep-bloque:not(.aceptado) .sep-lienzo');c.scrollIntoView({block:'center'});var r=c.getBoundingClientRect();return {X:r.x,Y:r.y,W:r.width,H:r.height}})()`, &m)
		raton := func(tipo input.MouseType, x, y float64) chromedp.Action {
			return input.DispatchMouseEvent(tipo, m.X+x*m.W, m.Y+y*m.H).WithButton(input.Left).WithClickCount(1)
		}
		n.correr(t, raton(input.MousePressed, x0, y0), raton(input.MouseMoved, x1, y1), raton(input.MouseReleased, x1, y1))
	}

	n.iniciaSesionAdmin(t, e.URL)
	n.correr(t,
		chromedp.Navigate(e.URL+"/admin/mantenimiento/inventario/productos"),
		chromedp.Click(`a[href$="/articulos/desde-foto"]`),
		chromedp.WaitVisible(`#fotoGrupo`),
		chromedp.SendKeys(`input[name="nombre"]`, "Monedero"),
		chromedp.SetValue(`select[name="categoria_id"]`, "1"),
		chromedp.SetValue(`input[name="precio_compra"]`, "3"),
		chromedp.SetValue(`input[name="precio_venta"]`, "8"),
		chromedp.SetUploadFiles(`#fotoGrupo`, []string{fotoDeVarios(t)}),
	)
	recortes("3")
	captura("1-separacion")

	// Sin aceptar no se guarda.
	n.correr(t, chromedp.Click(`#btnGuardar`), chromedp.WaitVisible(`#articuloAviso`))

	// Corregir: quitar la segunda pieza y volver a dibujarla.
	n.correr(t, chromedp.Click(`.sep-corregir`))
	arrastrar(0.73, 0.27, 0.73, 0.27) // tocar la azul
	n.correr(t, chromedp.Click(`.sep-quitar`))
	recortes("2")
	arrastrar(0.56, 0.11, 0.90, 0.43)
	recortes("3")
	captura("2-corregir")

	// Fondo blanco por pieza: la primera se marca antes de aceptar.
	n.correr(t, chromedp.Click(`.sep-recortes .sep-pieza .fondo-poner`))
	// Color de la esquina de una miniatura: blanco puro o el gris de la foto.
	esquina := func(sel string, i int, blanca bool) {
		signo := map[bool]string{true: "===", false: "!=="}[blanca]
		n.espera(t, fmt.Sprintf("fondo de %s %d (blanco=%v)", sel, i, blanca), fmt.Sprintf(`(function(){var d=document.querySelectorAll('%s')[%d].getContext('2d').getImageData(2,2,1,1).data;return (d[0]+d[1]+d[2]) %s 765})()`, sel, i, signo))
	}
	esquina(".sep-recortes canvas", 0, true)
	esquina(".sep-recortes canvas", 1, false)
	captura("2a-fondo-blanco")
	n.correr(t, chromedp.Click(`.sep-bloque:not(.aceptado) .sep-aceptar`))
	n.espera(t, "una fila por pieza", `document.querySelectorAll('#separador .color-fila').length === 3 && document.getElementById('colorFotos').files.length === 3`)
	// En las filas se puede quitar y volver a poner, y cambia el archivo a enviar.
	esquina(".sep-filas canvas", 0, true)
	peso := `document.getElementById('colorFotos').files[0].size`
	var conBlanco, sinBlanco int
	n.js(t, peso, &conBlanco)
	n.correr(t, chromedp.Click(`.sep-filas .fondo-restaurar`))
	esquina(".sep-filas canvas", 0, false)
	n.js(t, peso, &sinBlanco)
	if conBlanco == sinBlanco {
		t.Error("al desmarcar no cambió el archivo que se envía")
	}
	n.correr(t, chromedp.Click(`.sep-filas .fondo-poner`))
	esquina(".sep-filas canvas", 0, true)
	// Una segunda foto suma sus piezas a las de la primera.
	n.correr(t, chromedp.SetUploadFiles(`#fotoGrupo`, []string{fotoDeVarios(t)}))
	recortes("3")
	n.correr(t, chromedp.Click(`.sep-bloque:not(.aceptado) .sep-aceptar`))
	n.espera(t, "seis filas", `document.querySelectorAll('#separador .color-fila').length === 6 && document.getElementById('colorFotos').files.length === 6`)
	// Cada fila llega con su color sugerido; los repetidos se numeran.
	n.espera(t, "colores sugeridos", `[].map.call(document.querySelectorAll('[name=color_nombre]'), function(i){return i.value}).join() === 'Rojo,Verde,Azul,Rojo 2,Azul 2,Verde 2'`)
	captura("2b-sugeridos")
	var sinHuella int
	n.js(t, `[].filter.call(document.querySelectorAll('script[src], link[href^="/static/"]'), function(el){return !/\?v=[0-9a-f]{10}$/.test(el.getAttribute('src') || el.getAttribute('href'))}).length`, &sinHuella)
	if sinHuella != 0 {
		t.Errorf("%d archivos estáticos sin huella", sinHuella)
	}
	n.js(t, `['Rojo','Verde','Azul','Negro','Gris','Café'].forEach(function(c,i){document.querySelectorAll('[name=color_nombre]')[i].value=c;document.querySelectorAll('[name=color_existencia]')[i].value=String(i+1)})`, nil)
	captura("3-colores")

	n.correr(t, emulation.SetDeviceMetricsOverride(390, 844, 1, true))
	var desborda bool
	n.js(t, `document.documentElement.scrollWidth > innerWidth + 1`, &desborda)
	if desborda {
		t.Error("el formulario se desborda en el teléfono")
	}
	captura("4-movil")
	n.correr(t, emulation.ClearDeviceMetricsOverride())

	n.correr(t, chromedp.Click(`#btnGuardar`), chromedp.WaitVisible(`#productosTable`))
	captura("5-lista")
	ps := porNombre(t, e)
	for nombre, stock := range map[string]float64{"Rojo": 1, "Verde": 2, "Azul": 3, "Negro": 4, "Gris": 5, "Café": 6} {
		if ps["Monedero - "+nombre].Stock != stock {
			t.Fatalf("%s: %+v", nombre, ps)
		}
	}
	n.correr(t, emulation.SetDeviceMetricsOverride(390, 844, 1, true), chromedp.Sleep(300*time.Millisecond))
	var ancha bool
	n.js(t, `[].some.call(document.querySelectorAll('.acciones-head a'), function(a){return a.getBoundingClientRect().right > innerWidth + 1})`, &ancha)
	captura("6-lista-movil")
	if ancha {
		t.Error("los botones de la lista de productos se salen en el teléfono")
	}
	// En "Editar" también se separa, y varias fotos elegidas a la vez se revisan
	// una tras otra.
	n.correr(t, emulation.ClearDeviceMetricsOverride(),
		chromedp.Click(`a[href*="/articulos/"][href$="/editar"]`),
		chromedp.WaitVisible(`#fotoGrupo`),
		chromedp.SetUploadFiles(`#fotoGrupo`, []string{fotoDeVarios(t), fotoDeVarios(t)}),
	)
	n.espera(t, "las dos fotos separadas a la vez", `document.querySelectorAll('.sep-bloque').length === 2 && document.querySelectorAll('.sep-recortes canvas').length === 6`)
	captura("7-editar-dos-fotos")
	// Se acepta primero la de abajo: el orden de envío sigue al de la página.
	n.correr(t, chromedp.Click(`.sep-bloque:last-child .sep-aceptar`))
	n.espera(t, "filas de la segunda", `document.querySelectorAll('.sep-bloque:last-child .color-fila').length === 3`)
	// Con una foto sin revisar no se guarda.
	n.correr(t, chromedp.Click(`#btnGuardar`), chromedp.WaitVisible(`#articuloAviso`))
	n.correr(t, chromedp.Click(`.sep-bloque:first-child .sep-aceptar`))
	n.espera(t, "cada archivo en el lugar de su fila", `[].map.call(document.getElementById('colorFotos').files, function(f){return f.name.replace(/^pieza-\d+-/, '').replace('.jpg','')}).join() === '1-1,1-2,1-3,2-1,2-2,2-3'`)
	captura("8-editar-aceptadas")
	n.espera(t, "seis colores nuevos", `document.querySelectorAll('#separador .color-fila').length === 6 && document.getElementById('colorFotos').files.length === 6`)
	n.espera(t, "sin repetir los que ya estaban", `[].map.call(document.querySelectorAll('[name=color_nombre]'), function(i){return i.value}).join() === 'Rojo 3,Azul 3,Verde 3,Rojo 2,Azul 2,Verde 2'`)
	n.correr(t, chromedp.Click(`#btnGuardar`), chromedp.WaitVisible(`#productosTable`))
	if ps := porNombre(t, e); len(ps) != 12 {
		t.Fatalf("tras editar: %d productos", len(ps))
	}
	n.errores.exigeSinErrores(t, "separar foto de varios")
}
