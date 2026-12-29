package inventario

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"
)

// Artículos con colores.
//
// Un artículo con colores («Bolsa 4x6») es un grupo, y cada color («Rojo»,
// «Azul»…) es un producto normal que apunta a él. Así todo lo que trabaja por
// producto (kardex, reservas al pagar, pedidos, cancelaciones, anulaciones)
// lleva la existencia de cada color por separado sin saber que hay grupos.
//
// Los datos comunes (categoría, precios, descripción) se guardan en cada
// producto y se escriben siempre todos juntos desde GuardarGrupo; por eso los
// productos de un grupo no se editan sueltos. El nombre de cada uno se arma
// como «Artículo - Color»: es el que ven el carrito, el pedido y los reportes.

const (
	separadorColor = " - "
	// Juntos (más el separador) caben en productos.nombre, VARCHAR(150).
	maxNombreGrupo = 100
	maxColor       = 40
)

// ErrGrupoInvalido envuelve los errores por datos del formulario: su mensaje
// está pensado para mostrarse tal cual.
var ErrGrupoInvalido = errors.New("datos del artículo no válidos")

type errorGrupo string

func (e errorGrupo) Error() string        { return string(e) }
func (e errorGrupo) Is(target error) bool { return target == ErrGrupoInvalido }

// Grupo es un artículo con sus colores, ordenados por nombre.
type Grupo struct {
	ID      int
	Nombre  string
	Colores []Producto
}

// DatosGrupo son los datos comunes a todos los colores de un artículo.
type DatosGrupo struct {
	Nombre       string
	CategoriaID  int
	Descripcion  string
	PrecioCompra float64
	PrecioVenta  float64
}

// ColorNuevo es un color que se agrega al artículo: con ProductoID = 0 se crea
// el producto con su foto y su existencia inicial; con ProductoID distinto de
// 0 se incorpora un producto que ya existía, con su historial y sus fotos.
type ColorNuevo struct {
	Color      string
	Ruta       string
	Existencia float64
	ProductoID int
}

// ColorEditado son los cambios de un color que ya está en el artículo.
type ColorEditado struct {
	ProductoID int
	Color      string
	Activo     bool
	RutaNueva  string // si no está vacía, reemplaza la foto de portada
}

// GetGrupo devuelve el artículo con sus colores (activos e inactivos), o
// sql.ErrNoRows si no existe.
func GetGrupo(conn *sql.DB, id int) (Grupo, error) {
	g := Grupo{ID: id}
	if err := conn.QueryRow(`SELECT nombre FROM producto_grupos WHERE id = $1`, id).Scan(&g.Nombre); err != nil {
		return Grupo{}, err
	}
	rows, err := conn.Query(productoListaSQL+` WHERE p.grupo_id = $1 ORDER BY p.nombre, p.id`, id)
	if err != nil {
		return Grupo{}, err
	}
	defer rows.Close()
	g.Colores, err = scanProductos(rows)
	return g, err
}

func limpiarColor(color string) (string, error) {
	color = strings.Join(strings.Fields(color), " ")
	if color == "" {
		return "", errorGrupo("Escribe el color de cada foto.")
	}
	if utf8.RuneCountInString(color) > maxColor {
		return "", errorGrupo(fmt.Sprintf("El color «%s» es demasiado largo: el máximo son %d letras.", color, maxColor))
	}
	return color, nil
}

// GuardarGrupo crea (grupoID = 0) o actualiza un artículo con colores, todo en
// una transacción: o queda completo o no queda nada. Devuelve el id del
// artículo y las rutas de las fotos reemplazadas, para que el llamador borre
// esos archivos. fecha es la de los ingresos de existencia inicial.
func GuardarGrupo(conn *sql.DB, grupoID int, datos DatosGrupo, editados []ColorEditado, nuevos []ColorNuevo, fecha time.Time) (int, []string, error) {
	datos.Nombre = strings.Join(strings.Fields(datos.Nombre), " ")
	if datos.Nombre == "" {
		return 0, nil, errorGrupo("Escribe el nombre del artículo.")
	}
	if utf8.RuneCountInString(datos.Nombre) > maxNombreGrupo {
		return 0, nil, errorGrupo(fmt.Sprintf("El nombre del artículo es demasiado largo: el máximo son %d letras.", maxNombreGrupo))
	}
	if !(datos.PrecioCompra >= 0) || !(datos.PrecioVenta >= 0) {
		return 0, nil, errorGrupo("Los precios no pueden ser negativos.")
	}
	if grupoID == 0 && len(nuevos) == 0 {
		return 0, nil, errorGrupo("Agrega al menos un color.")
	}

	tx, err := conn.Begin()
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback()

	// La fila del grupo serializa dos ediciones simultáneas del mismo artículo.
	if grupoID == 0 {
		err = tx.QueryRow(`INSERT INTO producto_grupos (nombre) VALUES ($1) RETURNING id`, datos.Nombre).Scan(&grupoID)
	} else {
		err = tx.QueryRow(`UPDATE producto_grupos SET nombre = $1 WHERE id = $2 RETURNING id`, datos.Nombre, grupoID).Scan(&grupoID)
	}
	if err != nil {
		return 0, nil, err
	}

	// Mismo orden de bloqueo que el checkout: productos por id, antes de
	// tocarlos, para no quedar en deadlock con una venta en curso.
	var existentes []int64
	for _, n := range nuevos {
		if n.ProductoID != 0 {
			existentes = append(existentes, int64(n.ProductoID))
		}
	}
	if _, err := tx.Exec(
		`SELECT id FROM productos WHERE grupo_id = $1 OR id = ANY($2) ORDER BY id FOR UPDATE`,
		grupoID, pq.Array(existentes),
	); err != nil {
		return 0, nil, err
	}

	var reemplazadas []string
	for _, c := range editados {
		color, err := limpiarColor(c.Color)
		if err != nil {
			return 0, nil, err
		}
		res, err := tx.Exec(`UPDATE productos SET color = $1, activo = $2 WHERE id = $3 AND grupo_id = $4`,
			color, c.Activo, c.ProductoID, grupoID)
		if err != nil {
			return 0, nil, err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return 0, nil, errorGrupo("Uno de los colores ya no está en este artículo. Recarga la página.")
		}
		if c.RutaNueva != "" {
			vieja, err := reemplazarPortada(tx, c.ProductoID, c.RutaNueva)
			if err != nil {
				return 0, nil, err
			}
			if vieja != "" {
				reemplazadas = append(reemplazadas, vieja)
			}
		}
	}

	for _, c := range nuevos {
		color, err := limpiarColor(c.Color)
		if err != nil {
			return 0, nil, err
		}
		if c.ProductoID != 0 {
			res, err := tx.Exec(`UPDATE productos SET grupo_id = $1, color = $2 WHERE id = $3 AND grupo_id IS NULL`,
				grupoID, color, c.ProductoID)
			if err != nil {
				return 0, nil, err
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return 0, nil, errorGrupo(fmt.Sprintf("El producto elegido para «%s» no existe, está repetido o ya es parte de un artículo.", color))
			}
			continue
		}
		if !(c.Existencia >= 0 && c.Existencia < 1e9) {
			return 0, nil, errorGrupo(fmt.Sprintf("La existencia de «%s» no es válida.", color))
		}
		var id int
		if err := tx.QueryRow(
			`INSERT INTO productos (categoria_id, nombre, activo, grupo_id, color) VALUES ($1, $2, true, $3, $4) RETURNING id`,
			datos.CategoriaID, datos.Nombre, grupoID, color,
		).Scan(&id); err != nil {
			return 0, nil, err
		}
		if c.Ruta != "" {
			if _, err := tx.Exec(`INSERT INTO producto_fotos (producto_id, ruta, orden) VALUES ($1, $2, 0)`, id, c.Ruta); err != nil {
				return 0, nil, err
			}
		}
		if c.Existencia > 0 {
			if err := CreateMovimientoTx(tx, id, "ingreso", c.Existencia, "INGRESO INICIAL", false, 0, fecha); err != nil {
				return 0, nil, err
			}
		}
	}

	// Se comprueba sobre el resultado final, así intercambiar dos colores entre
	// sí en una misma edición es válido.
	var repetido string
	err = tx.QueryRow(
		`SELECT min(color) FROM productos WHERE grupo_id = $1 GROUP BY lower(color) HAVING count(*) > 1 LIMIT 1`, grupoID,
	).Scan(&repetido)
	if err == nil {
		return 0, nil, errorGrupo(fmt.Sprintf("El color «%s» está repetido en este artículo.", repetido))
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, nil, err
	}

	if _, err := tx.Exec(
		`UPDATE productos SET categoria_id = $1, descripcion = $2, precio_compra = $3, precio_venta = $4,
			nombre = $5::text || $6::text || color
		 WHERE grupo_id = $7`,
		datos.CategoriaID, datos.Descripcion, datos.PrecioCompra, datos.PrecioVenta, datos.Nombre, separadorColor, grupoID,
	); err != nil {
		return 0, nil, err
	}
	if err := tx.Commit(); err != nil {
		return 0, nil, err
	}
	return grupoID, reemplazadas, nil
}

// reemplazarPortada cambia la primera foto del producto y devuelve la ruta que
// tenía ("" si no tenía ninguna).
func reemplazarPortada(tx *sql.Tx, productoID int, ruta string) (string, error) {
	var fotoID int
	var vieja string
	err := tx.QueryRow(
		`SELECT id, ruta FROM producto_fotos WHERE producto_id = $1 ORDER BY orden, id LIMIT 1`, productoID,
	).Scan(&fotoID, &vieja)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = tx.Exec(`INSERT INTO producto_fotos (producto_id, ruta, orden) VALUES ($1, $2, 0)`, productoID, ruta)
		return "", err
	}
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(`UPDATE producto_fotos SET ruta = $1 WHERE id = $2`, ruta, fotoID)
	return vieja, err
}

// SepararColor saca un color de su artículo: vuelve a ser un producto suelto,
// con el nombre, los precios y el historial que tiene. Si era el último, el
// artículo desaparece.
func SepararColor(conn *sql.DB, productoID int) error {
	if _, err := conn.Exec(`UPDATE productos SET grupo_id = NULL, color = '' WHERE id = $1`, productoID); err != nil {
		return err
	}
	return borrarGruposVacios(conn)
}

func borrarGruposVacios(conn *sql.DB) error {
	_, err := conn.Exec(`DELETE FROM producto_grupos g WHERE NOT EXISTS (SELECT 1 FROM productos WHERE grupo_id = g.id)`)
	return err
}
