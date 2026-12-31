package e2e

import (
	"fmt"
	"testing"

	"github.com/chromedp/chromedp"
)

// La casilla "Fondo blanco" en una foto suelta: en un producto y en "Agregar
// colores".
func TestNavegadorFondoBlancoFotoSuelta(t *testing.T) {
	e, _ := entornoColores(t)
	n := nuevoNavegador(t)
	n.aceptar.Store(true)
	// La esquina de la miniatura: blanco puro, o el gris de la foto original.
	esquina := func(sel string, blanca bool) {
		signo := map[bool]string{true: "===", false: "!=="}[blanca]
		n.espera(t, fmt.Sprintf("%s blanco=%v", sel, blanca), fmt.Sprintf(`(function(){var c=document.querySelector('%s canvas');var d=c.getContext('2d').getImageData(3,c.height/2,1,1).data;return d[3]===255 && (d[0]+d[1]+d[2]) %s 765})()`, sel, signo))
	}
	peso := func(id string) (v int) {
		n.js(t, `document.getElementById('`+id+`').files[0].size`, &v)
		return v
	}
	probar := func(caja, input string) {
		esquina(caja, false)
		original := peso(input)
		n.correr(t, chromedp.Click(caja+` .color-blanco input`))
		esquina(caja, true)
		if peso(input) == original {
			t.Errorf("%s: se enviaría la foto sin cambiar", caja)
		}
		n.correr(t, chromedp.Click(caja+` .color-blanco input`))
		esquina(caja, false)
		if peso(input) != original {
			t.Errorf("%s: al desmarcar no volvió la original", caja)
		}
		n.correr(t, chromedp.Click(caja+` .color-blanco input`))
		esquina(caja, true)
	}

	n.iniciaSesionAdmin(t, e.URL)
	n.correr(t,
		chromedp.Navigate(e.URL+"/admin/mantenimiento/inventario/productos/nuevo"),
		chromedp.WaitVisible(`#fotos`),
		chromedp.SendKeys(`input[name="nombre"]`, "Cartera"),
		chromedp.SetValue(`select[name="categoria_id"]`, "1"),
		chromedp.SetValue(`input[name="precio_compra"]`, "3"),
		chromedp.SetValue(`input[name="precio_venta"]`, "8"),
		chromedp.SetUploadFiles(`#fotos`, []string{fotoDeVarios(t)}),
	)
	probar("#fotosNuevas", "fotos")
	n.correr(t, chromedp.Click(`#btnGuardar`), chromedp.Click(`#dlgNo`), chromedp.WaitVisible(`#productosTable`))
	if ps := porNombre(t, e); len(ps) != 1 {
		t.Fatalf("producto: %+v", ps)
	}

	n.correr(t,
		chromedp.Navigate(e.URL+"/admin/mantenimiento/inventario/articulos/nuevo"),
		chromedp.WaitVisible(`#colorFotos`),
		chromedp.SendKeys(`input[name="nombre"]`, "Monedero"),
		chromedp.SetValue(`select[name="categoria_id"]`, "1"),
		chromedp.SetValue(`input[name="precio_compra"]`, "3"),
		chromedp.SetValue(`input[name="precio_venta"]`, "8"),
		chromedp.SetUploadFiles(`#colorFotos`, []string{fotoDeVarios(t)}),
	)
	probar("#coloresNuevos", "colorFotos")
	n.correr(t, chromedp.Click(`#btnGuardar`), chromedp.WaitVisible(`#productosTable`))
	if ps := porNombre(t, e); len(ps) != 2 {
		t.Fatalf("artículo: %+v", ps)
	}
	// "Cambiar foto" de un color que ya existe.
	n.correr(t,
		chromedp.Click(`a[href*="/articulos/"][href$="/editar"]`),
		chromedp.WaitVisible(`input.color-cambio`),
		chromedp.SetUploadFiles(`input.color-cambio`, []string{fotoDeVarios(t)}),
	)
	var id string
	n.js(t, `document.querySelector('input.color-cambio').id`, &id)
	probar(".color-fila", id)
	var enviado int
	n.js(t, `document.getElementById('`+id+`').files[0].size`, &enviado)
	antes := porNombre(t, e)
	n.correr(t, chromedp.Click(`#btnGuardar`), chromedp.WaitVisible(`#productosTable`))
	if ps := porNombre(t, e); len(ps) != len(antes) || enviado == 0 {
		t.Fatalf("al cambiar la foto: %+v", ps)
	}
	n.errores.exigeSinErrores(t, "fondo blanco en foto suelta")
}
