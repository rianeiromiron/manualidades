package web

import (
	"database/sql"
	"errors"
	"log"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"

	"manualidades/internal/inventario"
	"manualidades/internal/storage"
)

// Pantallas de los artículos con colores (ver inventario/grupos.go): el alta y
// la edición en administración, y cómo se agrupan en la tienda, en Ingresos y
// consumos y en los reportes.

func rutaArticulo(id int) string {
	return "/admin/mantenimiento/inventario/articulos/" + strconv.Itoa(id) + "/editar"
}

func (a *App) ArticuloNuevo(w http.ResponseWriter, r *http.Request) {
	conn := a.requireDB(w, r, "inventario")
	if conn == nil {
		return
	}
	if r.Method == http.MethodGet {
		a.renderArticuloForm(w, r, conn, inventario.Grupo{}, inventario.DatosGrupo{}, "")
		return
	}
	datos, _, err := a.guardarArticulo(conn, r, inventario.Grupo{})
	if err != nil {
		a.renderArticuloForm(w, r, conn, inventario.Grupo{}, datos, mensajeArticulo(err))
		return
	}
	http.Redirect(w, r, "/admin/mantenimiento/inventario/productos", http.StatusSeeOther)
}

func (a *App) ArticuloEditar(w http.ResponseWriter, r *http.Request) {
	conn := a.requireDB(w, r, "inventario")
	if conn == nil {
		return
	}
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil {
		http.NotFound(w, r)
		return
	}
	grupo, err := inventario.GetGrupo(conn, id)
	if err != nil || len(grupo.Colores) == 0 {
		http.NotFound(w, r)
		return
	}

	if r.Method == http.MethodPost {
		datos, _, err := a.guardarArticulo(conn, r, grupo)
		if err != nil {
			a.renderArticuloForm(w, r, conn, grupo, datos, mensajeArticulo(err))
			return
		}
		http.Redirect(w, r, "/admin/mantenimiento/inventario/productos", http.StatusSeeOther)
		return
	}

	// Los datos comunes son iguales en todos los colores: se leen del primero.
	c := grupo.Colores[0]
	a.renderArticuloForm(w, r, conn, grupo, inventario.DatosGrupo{
		Nombre: grupo.Nombre, CategoriaID: c.CategoriaID, Descripcion: c.Descripcion,
		PrecioCompra: c.PrecioCompra, PrecioVenta: c.PrecioVenta,
	}, "")
}

// ColorSeparar saca un color de su artículo sin borrar nada: queda como un
// producto suelto con su historial.
func (a *App) ColorSeparar(w http.ResponseWriter, r *http.Request) {
	conn := a.requireDB(w, r, "inventario")
	if conn == nil {
		return
	}
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := inventario.SepararColor(conn, id); err != nil {
		log.Printf("artículos: no se pudo separar el producto %d: %v", id, err)
		http.Error(w, "no se pudo separar el color", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/mantenimiento/inventario/productos", http.StatusSeeOther)
}

var errFormularioArticulo = errors.New("Revisa los datos: falta la categoría, un precio o una existencia no es un número.")

func mensajeArticulo(err error) string {
	switch {
	case errors.Is(err, inventario.ErrGrupoInvalido), errors.Is(err, errFormularioArticulo):
		return err.Error() + " No se guardó nada; si habías elegido fotos, vuelve a elegirlas."
	case errors.Is(err, storage.ErrImagenInvalida), errors.Is(err, storage.ErrImagenGrande):
		return "No se guardó nada: " + err.Error() + "."
	}
	log.Printf("artículos: no se pudo guardar: %v", err)
	return "No se pudo guardar el artículo."
}

// guardarArticulo lee el formulario, guarda las fotos y escribe el artículo. Si
// algo falla no queda nada: la base se revierte y las fotos subidas se borran.
// Devuelve siempre los datos comunes leídos, para volver a mostrarlos.
func (a *App) guardarArticulo(conn *sql.DB, r *http.Request, grupo inventario.Grupo) (datos inventario.DatosGrupo, id int, err error) {
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		return datos, 0, err
	}
	datos = inventario.DatosGrupo{Nombre: r.FormValue("nombre"), Descripcion: r.FormValue("descripcion")}
	var errCat, errCompra, errVenta error
	datos.CategoriaID, errCat = strconv.Atoi(r.FormValue("categoria_id"))
	datos.PrecioCompra, errCompra = strconv.ParseFloat(r.FormValue("precio_compra"), 64)
	datos.PrecioVenta, errVenta = strconv.ParseFloat(r.FormValue("precio_venta"), 64)
	if errCat != nil || errCompra != nil || errVenta != nil {
		return datos, 0, errFormularioArticulo
	}

	var subidas []string
	defer func() {
		if err != nil {
			for _, ruta := range subidas {
				a.Storage.Delete(ruta)
			}
		}
	}()
	subir := func(fh *multipart.FileHeader) (string, error) {
		f, err := fh.Open()
		if err != nil {
			return "", err
		}
		defer f.Close()
		ruta, err := a.Storage.Save(fh.Filename, f)
		if err == nil {
			subidas = append(subidas, ruta)
		}
		return ruta, err
	}

	// Colores que ya estaban: color_<id>, activo_<id> y, si se cambia, foto_<id>.
	var editados []inventario.ColorEditado
	for _, c := range grupo.Colores {
		n := strconv.Itoa(c.ID)
		if !r.Form.Has("color_" + n) {
			continue
		}
		ed := inventario.ColorEditado{ProductoID: c.ID, Color: r.FormValue("color_" + n), Activo: r.FormValue("activo_"+n) == "on"}
		if fotos := r.MultipartForm.File["foto_"+n]; len(fotos) > 0 {
			if ed.RutaNueva, err = subir(fotos[0]); err != nil {
				return datos, 0, err
			}
		}
		editados = append(editados, ed)
	}

	// Colores nuevos: una foto, un nombre y una existencia por cada uno, en el
	// mismo orden.
	fotos, nombres, existencias := r.MultipartForm.File["color_fotos"], r.Form["color_nombre"], r.Form["color_existencia"]
	if len(fotos) != len(nombres) || len(fotos) != len(existencias) {
		return datos, 0, errFormularioArticulo
	}
	var nuevos []inventario.ColorNuevo
	for i, fh := range fotos {
		n := inventario.ColorNuevo{Color: nombres[i]}
		if txt := strings.TrimSpace(existencias[i]); txt != "" {
			if n.Existencia, err = strconv.ParseFloat(txt, 64); err != nil {
				return datos, 0, errFormularioArticulo
			}
		}
		if n.Ruta, err = subir(fh); err != nil {
			return datos, 0, err
		}
		nuevos = append(nuevos, n)
	}

	// Productos ya ingresados que pasan a ser un color de este artículo.
	ids, colores := r.Form["existente_id"], r.Form["existente_color"]
	if len(ids) != len(colores) {
		return datos, 0, errFormularioArticulo
	}
	for i := range ids {
		pid, errID := strconv.Atoi(ids[i])
		if errID != nil || pid <= 0 {
			return datos, 0, errFormularioArticulo
		}
		nuevos = append(nuevos, inventario.ColorNuevo{ProductoID: pid, Color: colores[i]})
	}

	hoy, _ := time.Parse("2006-01-02", time.Now().Format("2006-01-02"))
	id, reemplazadas, err := inventario.GuardarGrupo(conn, grupo.ID, datos, editados, nuevos, hoy)
	if err != nil {
		return datos, 0, err
	}
	for _, ruta := range reemplazadas {
		a.Storage.Delete(ruta)
	}
	return datos, id, nil
}

func (a *App) renderArticuloForm(w http.ResponseWriter, r *http.Request, conn *sql.DB, grupo inventario.Grupo, datos inventario.DatosGrupo, message string) {
	categorias, _ := inventario.ListCategorias(conn)
	productos, _ := inventario.ListProductos(conn)
	var sueltos []inventario.Producto
	for _, p := range productos {
		if p.GrupoID == 0 {
			sueltos = append(sueltos, p)
		}
	}
	accion := "/admin/mantenimiento/inventario/articulos/nuevo"
	// Si el guardado se rechaza, se vuelve a la misma pantalla.
	desdeFoto := strings.HasSuffix(r.URL.Path, "/desde-foto")
	if desdeFoto {
		accion = "/admin/mantenimiento/inventario/articulos/desde-foto"
	}
	if grupo.ID != 0 {
		accion = rutaArticulo(grupo.ID)
	}
	render(w, r, "articulo_form.html", map[string]any{
		"Title":      "Artículo con colores",
		"Active":     "inventario",
		"Datos":      datos,
		"Colores":    grupo.Colores,
		"Categorias": categorias,
		"Sueltos":    sueltos,
		"Message":    message,
		"EsNuevo":    grupo.ID == 0,
		"DesdeFoto":  desdeFoto,
		"FormAction": accion,
	})
}

// totalGrupo resume un artículo en la lista de productos.
type totalGrupo struct {
	Colores int
	Stock   float64
}

// opcionesArticulo es un tramo del selector de productos: los colores de un
// artículo (con su nombre como título) o productos sueltos (Articulo vacío).
type opcionesArticulo struct {
	GrupoID   int
	Articulo  string
	Stock     float64
	Productos []inventario.Producto
}

// agruparPorArticulo parte la lista en tramos. Cuenta con que ListProductos
// devuelve seguidos los colores de cada artículo.
func agruparPorArticulo(productos []inventario.Producto) []opcionesArticulo {
	var out []opcionesArticulo
	for _, p := range productos {
		if n := len(out); n == 0 || out[n-1].GrupoID != p.GrupoID {
			out = append(out, opcionesArticulo{GrupoID: p.GrupoID, Articulo: p.GrupoNombre})
		}
		u := &out[len(out)-1]
		u.Stock += p.Stock
		u.Productos = append(u.Productos, p)
	}
	return out
}

// resumenArticulo junta los colores de un artículo en un solo producto para
// mostrarlo en la tienda: su nombre, la portada de cada color, y como
// disponible la suma de los colores que de verdad se pueden pedir.
func resumenArticulo(colores []inventario.Producto) inventario.Producto {
	r := colores[0]
	r.Nombre, r.Color = r.GrupoNombre, ""
	r.FotoPortada, r.Fotos, r.Stock, r.Disponible = "", nil, 0, 0
	portadaDisponible := false
	for _, c := range colores {
		r.Stock += c.Stock
		hay := c.Disponible >= 1
		if hay {
			r.Disponible += c.Disponible
		}
		if c.FotoPortada == "" {
			continue
		}
		r.Fotos = append(r.Fotos, c.FotoPortada)
		if r.FotoPortada == "" || (hay && !portadaDisponible) {
			r.FotoPortada, portadaDisponible = c.FotoPortada, hay
		}
	}
	return r
}

// tarjetasCatalogo deja una sola tarjeta por artículo con colores.
func tarjetasCatalogo(productos []inventario.Producto) []inventario.Producto {
	var out []inventario.Producto
	for _, t := range agruparPorArticulo(productos) {
		if t.GrupoID == 0 {
			out = append(out, t.Productos...)
		} else {
			out = append(out, resumenArticulo(t.Productos))
		}
	}
	return out
}

// renderArticuloTienda muestra la página de un artículo con sus colores
// activos para que el cliente elija uno.
func (a *App) renderArticuloTienda(w http.ResponseWriter, conn *sql.DB, grupoID int) {
	grupo, err := inventario.GetGrupo(conn, grupoID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var colores []inventario.Producto
	for _, c := range grupo.Colores {
		if c.Activo {
			colores = append(colores, c)
		}
	}
	if len(colores) == 0 {
		http.Error(w, "404 page not found", http.StatusNotFound)
		return
	}
	if err := conDisponibilidad(conn, colores); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	resumen := resumenArticulo(colores)
	portada := resumen.FotoPortada
	resumen.Fotos = nil // las miniaturas son los propios botones de color
	if portada != "" {
		resumen.Fotos = []string{portada}
	}
	a.renderTienda(w, "tienda_producto.html", map[string]any{
		"Title":    resumen.Nombre,
		"Producto": resumen,
		"Colores":  colores,
	})
}

// totalesArticulo acumula, para los reportes, los totales de cada artículo con
// colores en el orden en que aparecen.
type totalesArticulo struct {
	cols    []string
	orden   []int
	nombres map[int]string
	sumas   map[int][]float64
}

func nuevoTotales(cols ...string) *totalesArticulo {
	return &totalesArticulo{cols: cols, nombres: map[int]string{}, sumas: map[int][]float64{}}
}

// sumar agrega una fila; los productos sueltos (grupo 0) no cuentan.
func (t *totalesArticulo) sumar(grupoID int, nombre string, valores ...float64) {
	if grupoID == 0 {
		return
	}
	if _, ok := t.sumas[grupoID]; !ok {
		t.orden = append(t.orden, grupoID)
		t.nombres[grupoID] = nombre
		t.sumas[grupoID] = make([]float64, len(t.cols))
	}
	for i, v := range valores {
		t.sumas[grupoID][i] += v
	}
}

// tabla arma la vista: la primera columna son cantidades y el resto dinero.
func (t *totalesArticulo) tabla() tablaVista {
	v := tablaVista{Cols: append([]string{"Artículo"}, t.cols...), Num: []bool{false}}
	for range t.cols {
		v.Num = append(v.Num, true)
	}
	for _, id := range t.orden {
		fila := []string{t.nombres[id]}
		for i, s := range t.sumas[id] {
			if i == 0 {
				fila = append(fila, cantidadTexto(s))
			} else {
				fila = append(fila, miles(s))
			}
		}
		v.Filas = append(v.Filas, fila)
	}
	return v
}
