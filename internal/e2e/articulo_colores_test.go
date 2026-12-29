package e2e

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"

	"manualidades/internal/inventario"
	"manualidades/internal/storage"
	"manualidades/internal/tienda"
)

func pngDe(t *testing.T, c color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 60, 40))
	for x := 0; x < 60; x++ {
		for y := 0; y < 40; y++ {
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

var tonos = map[string]color.Color{
	"Rojo": color.RGBA{200, 30, 30, 255}, "Azul": color.RGBA{30, 60, 200, 255}, "Verde": color.RGBA{30, 150, 60, 255},
}

// entornoColores es un entorno con almacenamiento de fotos y una categoría.
func entornoColores(t *testing.T) (*entorno, string) {
	t.Helper()
	e := nuevoEntorno(t, true)
	// La ruta con que el router sirve /media/productos/.
	dir := filepath.Join("media", "productos")
	st, err := storage.NewLocal(dir, "/media/productos")
	if err != nil {
		t.Fatal(err)
	}
	e.App.Storage = st
	if err := inventario.CreateCategoria(e.Conn, "Bolsas", ""); err != nil {
		t.Fatal(err)
	}
	return e, dir
}

type archivo struct {
	campo     string
	contenido []byte
}

func (c *cliente) postArchivos(path string, datos url.Values, archivos ...archivo) (*http.Response, string) {
	c.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, vs := range datos {
		for _, v := range vs {
			w.WriteField(k, v)
		}
	}
	for _, a := range archivos {
		p, _ := w.CreateFormFile(a.campo, "foto.png")
		p.Write(a.contenido)
	}
	w.Close()
	req, _ := http.NewRequest(http.MethodPost, c.base+path, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return c.hacer(req)
}

const rutaArticulos = "/admin/mantenimiento/inventario/articulos/"

func datosBolsa(csrf string) url.Values {
	return url.Values{
		"csrf": {csrf}, "nombre": {"Bolsa 4x6"}, "categoria_id": {"1"},
		"precio_compra": {"3"}, "precio_venta": {"8"}, "descripcion": {"Bolsa de tela"},
	}
}

// crearBolsa da de alta «Bolsa 4x6» con Rojo (5), Azul (2) y Verde (sin stock).
func crearBolsa(t *testing.T, c *cliente) {
	t.Helper()
	d := datosBolsa(c.csrf())
	d["color_nombre"] = []string{"Rojo", "Azul", "Verde"}
	d["color_existencia"] = []string{"5", "2", ""}
	resp, body := c.postArchivos(rutaArticulos+"nuevo", d,
		archivo{"color_fotos", pngDe(t, tonos["Rojo"])}, archivo{"color_fotos", pngDe(t, tonos["Azul"])}, archivo{"color_fotos", pngDe(t, tonos["Verde"])})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("crear artículo devolvió %d: %s", resp.StatusCode, body)
	}
}

// porNombre devuelve los productos por nombre.
func porNombre(t *testing.T, e *entorno) map[string]inventario.Producto {
	t.Helper()
	lista, err := inventario.ListProductos(e.Conn)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]inventario.Producto{}
	for _, p := range lista {
		out[p.Nombre] = p
	}
	return out
}

func archivosEn(t *testing.T, dir string) int {
	t.Helper()
	l, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return len(l)
}

func TestArticuloConColoresAltaTiendaYVenta(t *testing.T) {
	e, _ := entornoColores(t)
	c := e.cliente()
	c.entraComoAdmin()
	crearBolsa(t, c)

	ps := porNombre(t, e)
	rojo, azul, verde := ps["Bolsa 4x6 - Rojo"], ps["Bolsa 4x6 - Azul"], ps["Bolsa 4x6 - Verde"]
	if len(ps) != 3 || rojo.Stock != 5 || azul.Stock != 2 || verde.Stock != 0 || verde.ID == 0 {
		t.Fatalf("alta incorrecta: %+v", ps)
	}
	for _, p := range ps {
		if p.PrecioVenta != 8 || p.PrecioCompra != 3 || p.Descripcion != "Bolsa de tela" || len(p.Fotos) != 1 || p.GrupoID != rojo.GrupoID {
			t.Errorf("datos comunes incorrectos en %+v", p)
		}
	}

	publico := e.cliente()
	_, home := publico.get("/")
	if tarjetas(home) != 1 || !strings.Contains(home, "Elegir color") || strings.Contains(home, "Bolsa 4x6 - Rojo") {
		t.Error("el catálogo debe mostrar una sola tarjeta para el artículo")
	}
	_, pagina := publico.get(fmt.Sprintf("/producto/%d", azul.ID))
	if strings.Count(pagina, `class="t-color"`) != 3 {
		t.Error("la página del artículo debe ofrecer los 3 colores")
	}

	// Un cliente reserva y paga 2 azules: solo baja el azul.
	lineas, total, err := tienda.CotizarCarrito(e.Conn, []tienda.ItemCarrito{{ProductoID: azul.ID, Cantidad: 2}})
	if err != nil || total != 16 || lineas[0].Nombre != "Bolsa 4x6 - Azul" {
		t.Fatalf("cotización: %+v %v %v", lineas, total, err)
	}
	in, err := tienda.IniciarPago(e.Conn, "", tienda.DatosPedido{ClienteNombre: "Ana", ClienteTelefono: "5", MetodoEntrega: "recoger"}, lineas, total)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := tienda.CotizarCarrito(e.Conn, nil); err == nil {
		t.Error("carrito vacío debía fallar")
	}
	if _, err := tienda.IniciarPago(e.Conn, "", tienda.DatosPedido{ClienteNombre: "Beto", ClienteTelefono: "5", MetodoEntrega: "recoger"}, lineas, total); !errors.Is(err, inventario.ErrStockInsuficiente) {
		t.Errorf("con el azul reservado no se puede vender otro azul, aunque haya rojos: %v", err)
	}
	if err := tienda.ConfirmarPago(e.Conn, in, tienda.ResultadoPago{Referencia: "R"}); err != nil {
		t.Fatal(err)
	}
	ps = porNombre(t, e)
	if ps["Bolsa 4x6 - Azul"].Stock != 0 || ps["Bolsa 4x6 - Rojo"].Stock != 5 {
		t.Errorf("la venta debía descontar solo el azul: %+v", ps)
	}

	// Ingreso manual a un color.
	c.post("/admin/mantenimiento/inventario/movimientos", url.Values{"csrf": {c.csrf()}, "producto_id": {fmt.Sprint(verde.ID)},
		"tipo": {"ingreso"}, "cantidad": {"4"}, "fecha": {time.Now().Format("2006-01-02")}})
	if s := porNombre(t, e)["Bolsa 4x6 - Verde"].Stock; s != 4 {
		t.Errorf("verde = %v, quería 4", s)
	}
	_, movs := c.get("/admin/mantenimiento/inventario/movimientos")
	if !strings.Contains(movs, `<optgroup label="Bolsa 4x6 (total: 9)">`) {
		t.Error("el selector de movimientos debe reunir los colores bajo su artículo")
	}

	for ruta, quiero := range map[string]string{
		"/admin/reportes/productos": "16.00", "/admin/reportes/utilidad": "10.00", "/admin/reportes/stock": "27.00",
	} {
		resp, body := c.get(ruta)
		_, seccion, ok := strings.Cut(body, "Total por artículo con colores")
		if resp.StatusCode != 200 || !ok || !strings.Contains(seccion, quiero) {
			t.Errorf("%s (%d): falta el total por artículo con %s", ruta, resp.StatusCode, quiero)
		}
	}
}

func TestArticuloConColoresEdicion(t *testing.T) {
	e, dir := entornoColores(t)
	c := e.cliente()
	c.entraComoAdmin()
	crearBolsa(t, c)
	ps := porNombre(t, e)
	rojo, azul, verde := ps["Bolsa 4x6 - Rojo"], ps["Bolsa 4x6 - Azul"], ps["Bolsa 4x6 - Verde"]
	editar := fmt.Sprintf("%s%d/editar", rutaArticulos, rojo.GrupoID)

	// Editar un color suelto lleva al artículo.
	resp, _ := c.get(fmt.Sprintf("/admin/mantenimiento/inventario/productos/%d/editar", rojo.ID))
	if resp.Header.Get("Location") != editar {
		t.Errorf("editar un color redirige a %q, quería %q", resp.Header.Get("Location"), editar)
	}
	if resp, body := c.get(editar); resp.StatusCode != 200 || !strings.Contains(body, `value="Azul"`) {
		t.Errorf("la edición no abre bien (%d)", resp.StatusCode)
	}

	// Intercambia Rojo y Azul, oculta Verde, sube el precio y cambia una foto.
	d := datosBolsa(c.csrf())
	d.Set("nombre", "Bolsa  mediana ")
	d.Set("precio_venta", "9.5")
	id := func(p inventario.Producto) string { return fmt.Sprint(p.ID) }
	d.Set("color_"+id(rojo), "Azul")
	d.Set("activo_"+id(rojo), "on")
	d.Set("color_"+id(azul), "Rojo")
	d.Set("activo_"+id(azul), "on")
	d.Set("color_"+id(verde), "Verde")
	if resp, body := c.postArchivos(editar, d, archivo{"foto_" + id(rojo), pngDe(t, tonos["Verde"])}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("editar devolvió %d: %s", resp.StatusCode, body)
	}
	ps = porNombre(t, e)
	nuevoAzul := ps["Bolsa mediana - Azul"]
	if nuevoAzul.ID != rojo.ID || nuevoAzul.Stock != 5 || nuevoAzul.PrecioVenta != 9.5 || nuevoAzul.FotoPortada == rojo.FotoPortada || ps["Bolsa mediana - Verde"].Activo {
		t.Errorf("edición incorrecta: %+v", ps)
	}
	if n := archivosEn(t, dir); n != 3 {
		t.Errorf("hay %d fotos en disco, quería 3 (la reemplazada se borra)", n)
	}
	if _, pagina := e.cliente().get(fmt.Sprintf("/producto/%d", rojo.ID)); strings.Count(pagina, `class="t-color"`) != 2 {
		t.Error("un color oculto no debe ofrecerse en la tienda")
	}

	// Un color repetido (aunque cambien las mayúsculas) no guarda nada.
	d.Set("color_"+id(azul), "AZUL")
	d["color_nombre"], d["color_existencia"] = []string{"Negro"}, []string{"1"}
	resp, body := c.postArchivos(editar, d, archivo{"color_fotos", pngDe(t, color.Black)})
	if resp.StatusCode != 200 || !strings.Contains(body, "está repetido") {
		t.Errorf("color repetido: %d", resp.StatusCode)
	}
	if len(porNombre(t, e)) != 3 || archivosEn(t, dir) != 3 {
		t.Error("un guardado rechazado dejó productos o fotos sueltas")
	}

	// Un archivo que no es imagen tampoco deja nada a medias.
	d.Set("color_"+id(azul), "Rojo")
	d["color_nombre"], d["color_existencia"] = []string{"Negro", "Gris"}, []string{"1", "1"}
	_, body = c.postArchivos(editar, d, archivo{"color_fotos", pngDe(t, color.Black)}, archivo{"color_fotos", []byte("no soy imagen")})
	if !strings.Contains(body, "no es una imagen válida") || len(porNombre(t, e)) != 3 || archivosEn(t, dir) != 3 {
		t.Error("una foto inválida debía rechazar todo sin dejar restos")
	}
	d["color_nombre"], d["color_existencia"] = []string{"Negro"}, []string{"NaN"}
	_, body = c.postArchivos(editar, d, archivo{"color_fotos", pngDe(t, color.Black)})
	if !strings.Contains(body, "no es válida") || archivosEn(t, dir) != 3 {
		t.Error("una existencia inválida debía rechazarse")
	}
}

func TestArticuloAgrupaYSeparaProductosExistentes(t *testing.T) {
	e, _ := entornoColores(t)
	var ids []string
	for i, n := range []string{"Bolsita roja", "Bolsita azul"} {
		id, err := inventario.CreateProducto(e.Conn, inventario.Producto{CategoriaID: 1, Nombre: n, PrecioCompra: 1, PrecioVenta: 5, Activo: true})
		if err != nil {
			t.Fatal(err)
		}
		if err := inventario.CreateMovimiento(e.Conn, id, "ingreso", float64(i+3), "", false, 0, time.Now()); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, fmt.Sprint(id))
	}
	c := e.cliente()
	c.entraComoAdmin()
	d := datosBolsa(c.csrf())
	d["existente_id"], d["existente_color"] = ids, []string{"Rojo", "Azul"}
	if resp, body := c.postArchivos(rutaArticulos+"nuevo", d); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("agrupar devolvió %d: %s", resp.StatusCode, body)
	}
	ps := porNombre(t, e)
	rojo, azul := ps["Bolsa 4x6 - Rojo"], ps["Bolsa 4x6 - Azul"]
	if len(ps) != 2 || rojo.Stock != 3 || azul.Stock != 4 || rojo.PrecioVenta != 8 {
		t.Fatalf("agrupar perdió datos: %+v", ps)
	}

	// No se puede robar un color a otro artículo.
	d["existente_id"], d["existente_color"] = ids[:1], []string{"Rojo"}
	if resp, _ := c.postArchivos(rutaArticulos+"nuevo", d); resp.StatusCode != 200 {
		t.Errorf("agrupar un producto ya agrupado devolvió %d", resp.StatusCode)
	}

	for _, id := range ids {
		c.post("/admin/mantenimiento/inventario/productos/"+id+"/separar", url.Values{"csrf": {c.csrf()}})
	}
	ps = porNombre(t, e)
	if p := ps["Bolsa 4x6 - Rojo"]; p.GrupoID != 0 || p.Stock != 3 {
		t.Errorf("separar: %+v", p)
	}
	var grupos int
	e.Conn.QueryRow(`SELECT count(*) FROM producto_grupos`).Scan(&grupos)
	if grupos != 0 {
		t.Errorf("quedaron %d artículos vacíos", grupos)
	}
}

func TestNavegadorArticuloConColores(t *testing.T) {
	e, _ := entornoColores(t)
	n := nuevoNavegador(t)
	n.aceptar.Store(true)
	var rutas []string
	for _, nombre := range []string{"Rojo", "Azul", "Verde"} {
		r := filepath.Join(t.TempDir(), nombre+".png")
		if err := os.WriteFile(r, pngDe(t, tonos[nombre]), 0o644); err != nil {
			t.Fatal(err)
		}
		rutas = append(rutas, r)
	}
	captura := func(nombre string) {
		dir := os.Getenv("E2E_CAPTURAS")
		if dir == "" {
			return
		}
		var b []byte
		n.correr(t, chromedp.Sleep(300*time.Millisecond), chromedp.FullScreenshot(&b, 100))
		os.WriteFile(filepath.Join(dir, nombre+".png"), b, 0o644)
	}

	n.iniciaSesionAdmin(t, e.URL)
	n.correr(t,
		chromedp.Navigate(e.URL+rutaArticulos+"nuevo"),
		chromedp.SendKeys(`input[name="nombre"]`, "Bolsa 4x6"),
		chromedp.SetValue(`select[name="categoria_id"]`, "1"),
		chromedp.SetValue(`input[name="precio_compra"]`, "3"),
		chromedp.SetValue(`input[name="precio_venta"]`, "8"),
		// En dos tandas: la segunda no debe borrar la primera.
		chromedp.SetUploadFiles(`#colorFotos`, rutas[:2]),
		chromedp.SetUploadFiles(`#colorFotos`, rutas[2:]),
	)
	n.espera(t, "una fila por foto", `document.querySelectorAll('#coloresNuevos .color-fila').length === 3 && document.getElementById('colorFotos').files.length === 3`)
	poner := func(i int, color, existencia string) {
		n.js(t, fmt.Sprintf(`document.querySelectorAll('[name=color_nombre]')[%d].value=%q, document.querySelectorAll('[name=color_existencia]')[%d].value=%q`, i, color, i, existencia), nil)
	}
	poner(0, "Rojo", "5")
	poner(1, "rojo", "2")
	poner(2, "Verde", "")
	n.correr(t, chromedp.Click(`#btnGuardar`), chromedp.WaitVisible(`#articuloAviso`))
	poner(1, "Azul", "2")
	captura("1-alta")
	n.correr(t, chromedp.Click(`#btnGuardar`), chromedp.WaitVisible(`#productosTable`))
	captura("2-lista")
	ps := porNombre(t, e)
	if ps["Bolsa 4x6 - Rojo"].Stock != 5 || ps["Bolsa 4x6 - Azul"].Stock != 2 || len(ps) != 3 {
		t.Fatalf("alta desde el navegador: %+v", ps)
	}
	azul := ps["Bolsa 4x6 - Azul"]
	n.correr(t, chromedp.Navigate(fmt.Sprintf("%s%s%d/editar", e.URL, rutaArticulos, azul.GrupoID)), chromedp.WaitVisible(`#btnGuardar`))
	captura("3-edicion")

	n.correr(t, chromedp.Navigate(e.URL+"/"), chromedp.WaitVisible(`.t-card`))
	captura("4-catalogo")
	n.correr(t, chromedp.Click(`.t-card-actions a`), chromedp.WaitVisible(`#tColores`))
	var bloqueado bool
	n.js(t, `document.getElementById('tAgregarBtn').disabled && document.querySelectorAll('.t-color:disabled').length === 1`, &bloqueado)
	if !bloqueado {
		t.Error("sin color elegido no se debe poder agregar, y el agotado debe salir desactivado")
	}
	elegir := func(p inventario.Producto) {
		n.correr(t, chromedp.Click(fmt.Sprintf(`.t-color[data-id="%d"]`, p.ID)))
	}
	elegir(azul)
	n.correr(t, chromedp.SetValue(`#tCantidad`, "9"), chromedp.Click(`#tAgregarBtn`))
	n.espera(t, "el tope del azul es 2", fmt.Sprintf(`Carrito.cantidadEnCarrito(%d) === 2`, azul.ID))
	captura("5-tienda")
	rojo := ps["Bolsa 4x6 - Rojo"]
	elegir(rojo)
	n.correr(t, chromedp.SetValue(`#tCantidad`, "1"))
	n.espera(t, "con otro color se puede seguir agregando", `!document.getElementById('tAgregarBtn').disabled`)
	n.correr(t, chromedp.Click(`#tAgregarBtn`))
	n.espera(t, "rojo en el carrito", fmt.Sprintf(`Carrito.cantidadEnCarrito(%d) === 1`, rojo.ID))
	n.correr(t, chromedp.Navigate(e.URL+"/carrito"), chromedp.WaitVisible(`.t-linea`))
	n.espera(t, "el carrito nombra cada color", `document.getElementById('tLineas').textContent.includes('Bolsa 4x6 - Azul') && document.getElementById('tLineas').textContent.includes('Bolsa 4x6 - Rojo')`)
	captura("6-carrito")

	// En el teléfono nada se sale de la pantalla.
	n.correr(t, emulation.SetDeviceMetricsOverride(390, 844, 1, true))
	for i, ruta := range []string{fmt.Sprintf("/producto/%d", azul.ID), fmt.Sprintf("%s%d/editar", rutaArticulos, azul.GrupoID)} {
		n.correr(t, chromedp.Navigate(e.URL+ruta), chromedp.WaitReady(`body`))
		var desborda bool
		n.js(t, `document.documentElement.scrollWidth > innerWidth + 1`, &desborda)
		if desborda {
			t.Errorf("%s se desborda en el teléfono", ruta)
		}
		captura(fmt.Sprintf("7-movil-%d", i))
	}
	n.errores.exigeSinErrores(t, "artículo con colores")
}
