package web

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"

	"manualidades/internal/inventario"
)

const maxUploadBytes = 20 << 20 // 20 MB por request

func (a *App) ProductosList(w http.ResponseWriter, r *http.Request) {
	conn := a.requireDB(w, r, "inventario")
	if conn == nil {
		return
	}
	productos, err := inventario.ListProductos(conn)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	categorias, err := inventario.ListCategorias(conn)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	totales := map[int]totalGrupo{}
	for _, p := range productos {
		if p.GrupoID != 0 {
			t := totales[p.GrupoID]
			t.Colores++
			t.Stock += p.Stock
			totales[p.GrupoID] = t
		}
	}
	render(w, r, "productos_list.html", map[string]any{
		"Totales":    totales,
		"Title":      "Productos",
		"Active":     "inventario",
		"Productos":  productos,
		"Categorias": categorias,
	})
}

func (a *App) ProductoNuevo(w http.ResponseWriter, r *http.Request) {
	conn := a.requireDB(w, r, "inventario")
	if conn == nil {
		return
	}

	if r.Method == http.MethodGet {
		a.renderProductoForm(w, r, conn, inventario.Producto{Activo: true}, nil, "")
		return
	}

	p, err := a.parseProductoForm(r)
	if err != nil {
		a.renderProductoForm(w, r, conn, p, nil, err.Error())
		return
	}

	id, err := inventario.CreateProducto(conn, p)
	if err != nil {
		a.renderProductoForm(w, r, conn, p, nil, "No se pudo crear el producto: "+err.Error())
		return
	}

	// Existencia inicial opcional: se registra como un ingreso.
	if txt := strings.TrimSpace(r.FormValue("existencia_inicial")); txt != "" {
		cant, err := strconv.ParseFloat(txt, 64)
		if err == nil && cant > 0 {
			hoy, _ := time.Parse("2006-01-02", time.Now().Format("2006-01-02"))
			if err := inventario.CreateMovimiento(conn, id, "ingreso", cant, "INGRESO INICIAL", false, 0, hoy); err != nil {
				http.Redirect(w, r, "/admin/mantenimiento/inventario/productos/"+strconv.Itoa(id)+"/editar?inicialError=1", http.StatusSeeOther)
				return
			}
		}
	}

	if err := a.guardarFotos(conn, r, id); err != nil {
		http.Redirect(w, r, "/admin/mantenimiento/inventario/productos/"+strconv.Itoa(id)+"/editar?fotoError=1", http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/admin/mantenimiento/inventario/productos", http.StatusSeeOther)
}

func (a *App) ProductoEditar(w http.ResponseWriter, r *http.Request) {
	conn := a.requireDB(w, r, "inventario")
	if conn == nil {
		return
	}

	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil {
		http.NotFound(w, r)
		return
	}

	// Los colores de un artículo se editan juntos: suelto, quedaría con precio o
	// nombre distintos a los demás.
	actual, err := inventario.GetProducto(conn, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if actual.GrupoID != 0 {
		http.Redirect(w, r, rutaArticulo(actual.GrupoID), http.StatusSeeOther)
		return
	}

	if r.Method == http.MethodPost {
		p, err := a.parseProductoForm(r)
		p.ID = id
		if err != nil {
			fotos, _ := inventario.ListFotos(conn, id)
			a.renderProductoForm(w, r, conn, p, fotos, err.Error())
			return
		}

		if err := inventario.UpdateProducto(conn, p); err != nil {
			fotos, _ := inventario.ListFotos(conn, id)
			a.renderProductoForm(w, r, conn, p, fotos, "No se pudo guardar: "+err.Error())
			return
		}

		err = a.reemplazarFotos(conn, r, id)
		if err == nil {
			err = a.guardarFotos(conn, r, id)
		}
		if err != nil {
			http.Redirect(w, r, "/admin/mantenimiento/inventario/productos/"+strconv.Itoa(id)+"/editar?fotoError=1", http.StatusSeeOther)
			return
		}

		http.Redirect(w, r, "/admin/mantenimiento/inventario/productos", http.StatusSeeOther)
		return
	}

	fotos, _ := inventario.ListFotos(conn, id)

	msg := ""
	if r.URL.Query().Get("inicialError") != "" {
		msg = "El producto se guardó, pero no se pudo registrar la existencia inicial. Regístrala como un ingreso en Movimientos."
	}
	if r.URL.Query().Get("fotoError") != "" {
		msg = "El producto se guardó, pero una o más fotos no se pudieron subir. Usa imágenes JPG, PNG o WebP de hasta 10 MB."
	}
	a.renderProductoForm(w, r, conn, actual, fotos, msg)
}

func (a *App) ProductoEliminar(w http.ResponseWriter, r *http.Request) {
	conn := a.requireDB(w, r, "inventario")
	if conn == nil {
		return
	}
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil {
		http.NotFound(w, r)
		return
	}

	fotos, _ := inventario.ListFotos(conn, id)

	if err := inventario.DeleteProducto(conn, id); err != nil {
		http.Error(w, "no se pudo eliminar (¿tiene movimientos registrados?): "+err.Error(), http.StatusBadRequest)
		return
	}

	for _, f := range fotos {
		a.Storage.Delete(f.Ruta)
	}

	http.Redirect(w, r, "/admin/mantenimiento/inventario/productos", http.StatusSeeOther)
}

func (a *App) FotoEliminar(w http.ResponseWriter, r *http.Request) {
	conn := a.requireDB(w, r, "inventario")
	if conn == nil {
		return
	}
	vars := mux.Vars(r)
	productoID := vars["id"]
	fotoID, err := strconv.Atoi(vars["fotoId"])
	if err != nil {
		http.NotFound(w, r)
		return
	}

	ruta, err := inventario.DeleteFoto(conn, fotoID)
	if err == nil {
		a.Storage.Delete(ruta)
	}

	http.Redirect(w, r, "/admin/mantenimiento/inventario/productos/"+productoID+"/editar", http.StatusSeeOther)
}

func (a *App) parseProductoForm(r *http.Request) (inventario.Producto, error) {
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		return inventario.Producto{}, err
	}

	categoriaID, err := strconv.Atoi(r.FormValue("categoria_id"))
	if err != nil {
		return inventario.Producto{}, err
	}
	precioCompra, err := strconv.ParseFloat(r.FormValue("precio_compra"), 64)
	if err != nil {
		return inventario.Producto{}, err
	}
	precioVenta, err := strconv.ParseFloat(r.FormValue("precio_venta"), 64)
	if err != nil {
		return inventario.Producto{}, err
	}

	return inventario.Producto{
		CategoriaID:  categoriaID,
		Nombre:       r.FormValue("nombre"),
		Descripcion:  r.FormValue("descripcion"),
		PrecioCompra: precioCompra,
		PrecioVenta:  precioVenta,
		Activo:       r.FormValue("activo") == "on",
	}, nil
}

// reemplazarFotos cambia cada foto del producto que llegó en "reemplazo_{id}"
// (la versión con fondo blanco) y borra el archivo anterior. Solo se miran las
// fotos de este producto.
func (a *App) reemplazarFotos(conn *sql.DB, r *http.Request, productoID int) error {
	if r.MultipartForm == nil {
		return nil
	}
	fotos, err := inventario.ListFotos(conn, productoID)
	if err != nil {
		return err
	}
	for _, f := range fotos {
		nuevas := r.MultipartForm.File["reemplazo_"+strconv.Itoa(f.ID)]
		if len(nuevas) == 0 {
			continue
		}
		file, err := nuevas[0].Open()
		if err != nil {
			return err
		}
		ruta, err := a.Storage.Save(nuevas[0].Filename, file)
		file.Close()
		if err != nil {
			return err
		}
		if err := inventario.CambiarRutaFoto(conn, productoID, f.ID, ruta); err != nil {
			a.Storage.Delete(ruta)
			return err
		}
		a.Storage.Delete(f.Ruta)
	}
	return nil
}

// guardarFotos toma los archivos del campo "fotos" (input multiple) y los
// sube al storage configurado, registrando cada uno en producto_fotos.
func (a *App) guardarFotos(conn *sql.DB, r *http.Request, productoID int) error {
	if r.MultipartForm == nil {
		return nil
	}
	files := r.MultipartForm.File["fotos"]
	if len(files) == 0 {
		return nil
	}

	existentes, err := inventario.CountFotos(conn, productoID)
	if err != nil {
		return err
	}

	for i, fh := range files {
		file, err := fh.Open()
		if err != nil {
			return err
		}
		ruta, err := a.Storage.Save(fh.Filename, file)
		file.Close()
		if err != nil {
			return err
		}
		if err := inventario.AddFoto(conn, productoID, ruta, existentes+i); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) renderProductoForm(w http.ResponseWriter, r *http.Request, conn *sql.DB, p inventario.Producto, fotos []inventario.Foto, message string) {
	categorias, _ := inventario.ListCategorias(conn)

	fotosURL := make([]map[string]any, 0, len(fotos))
	for _, f := range fotos {
		fotosURL = append(fotosURL, map[string]any{
			"ID":  f.ID,
			"URL": a.Storage.URL(f.Ruta),
		})
	}

	formAction := "/admin/mantenimiento/inventario/productos/nuevo"
	if p.ID != 0 {
		formAction = "/admin/mantenimiento/inventario/productos/" + strconv.Itoa(p.ID) + "/editar"
	}

	render(w, r, "producto_form.html", map[string]any{
		"Title":      "Producto",
		"Active":     "inventario",
		"Producto":   p,
		"Fotos":      fotosURL,
		"Categorias": categorias,
		"Message":    message,
		"EsNuevo":    p.ID == 0,
		"FormAction": formAction,
	})
}
