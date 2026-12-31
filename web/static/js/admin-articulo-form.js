// Formulario de un artículo con colores: por cada foto elegida aparece una fila
// con su miniatura, el nombre del color y la existencia inicial.
(function () {
  var form = document.getElementById('formArticulo');
  if (!form) return;
  var selector = document.getElementById('colorFotos');
  var lista = document.getElementById('coloresNuevos');
  var aviso = document.getElementById('articuloAviso');
  var guardar = document.getElementById('btnGuardar');
  var filas = []; // { archivo, el }: en el mismo orden que se envían

  // El input solo recuerda la última selección: se le devuelven todas las fotos
  // acumuladas para que viajen en el mismo orden que las filas.
  function sincronizarArchivos() {
    var dt = new DataTransfer();
    filas.forEach(function (f) { dt.items.add(f.archivo); });
    selector.files = dt.files;
  }

  function campo(titulo, atributos) {
    var label = document.createElement('label');
    var span = document.createElement('span');
    span.textContent = titulo;
    var input = document.createElement('input');
    Object.keys(atributos).forEach(function (k) { input.setAttribute(k, atributos[k]); });
    label.appendChild(span);
    label.appendChild(input);
    return label;
  }

  // La miniatura se dibuja en un canvas: la política de seguridad del sitio no
  // permite imágenes blob: ni data:.
  // Devuelve el canvas y una promesa con el color que se le ve a la foto.
  function miniatura(archivo) {
    var canvas = document.createElement('canvas');
    canvas.className = 'color-foto';
    canvas.width = canvas.height = 160;
    var color = createImageBitmap(archivo).then(function (img) {
      var lado = Math.min(img.width, img.height);
      canvas.getContext('2d').drawImage(img, (img.width - lado) / 2, (img.height - lado) / 2, lado, lado, 0, 0, 160, 160);
      // Para el color se usa la foto completa, en chico.
      var k = Math.min(1, 160 / Math.max(img.width, img.height));
      var c = document.createElement('canvas');
      c.width = Math.max(1, Math.round(img.width * k));
      c.height = Math.max(1, Math.round(img.height * k));
      var ctx = c.getContext('2d');
      ctx.drawImage(img, 0, 0, c.width, c.height);
      img.close();
      return window.nombrarColor(ctx.getImageData(0, 0, c.width, c.height).data, c.width, c.height);
    }).catch(function () { return ''; /* el servidor dirá si no es una imagen válida */ });
    return { canvas: canvas, color: color };
  }

  // Si el color ya está en otra fila se numera ("Azul 2"): no puede repetirse.
  function libre(color) {
    var usados = Array.prototype.map.call(form.querySelectorAll('.color-nombre'), function (i) {
      return i.value.trim().replace(/\s+/g, ' ').toLowerCase();
    });
    var nombre = color;
    for (var n = 2; usados.indexOf(nombre.toLowerCase()) >= 0; n++) nombre = color + ' ' + n;
    return nombre;
  }

  // Las sugerencias se escriben en el orden de las filas, aunque una foto se lea
  // antes que otra.
  var cola = Promise.resolve();
  function sugerir(fila, color) {
    var input = fila.el.querySelector('.color-nombre');
    var titulo = input.parentNode.querySelector('span');
    input.addEventListener('input', function () { titulo.textContent = 'Color'; });
    cola = cola.then(function () { return color; }).then(function (nombre) {
      if (!nombre || input.value || filas.indexOf(fila) < 0) return;
      input.value = libre(nombre);
      titulo.textContent = 'Color (sugerido, revísalo)';
      // Al tocarlo queda seleccionado: basta escribir para cambiarlo.
      input.addEventListener('focus', function () {
        if (titulo.textContent !== 'Color') input.select();
      });
    });
  }

  // Una pieza recortada llega con dos versiones: con su fondo y en blanco.
  function casillaBlanco(fila, pieza, canvas) {
    var etiqueta = document.createElement('label');
    etiqueta.className = 'checkbox-row color-blanco';
    var casilla = document.createElement('input');
    casilla.type = 'checkbox';
    casilla.checked = pieza.usarBlanco;
    var texto = document.createElement('span');
    texto.textContent = 'Fondo blanco';
    etiqueta.appendChild(casilla);
    etiqueta.appendChild(texto);
    casilla.addEventListener('change', function () {
      fila.archivo = casilla.checked ? pieza.blanco : pieza.original;
      var nuevo = miniatura(fila.archivo).canvas;
      nuevo.className = canvas.className;
      fila.el.replaceChild(nuevo, canvas);
      canvas = nuevo;
      sincronizarArchivos();
    });
    return etiqueta;
  }

  function agregarFila(entrada) {
    var pieza = entrada.original ? entrada : null;
    var archivo = !pieza ? entrada : pieza.usarBlanco ? pieza.blanco : pieza.original;
    var el = document.createElement('div');
    el.className = 'color-fila';
    var fila = { archivo: archivo, el: el };
    // El color se deduce siempre del recorte original.
    var mini = miniatura(pieza ? pieza.original : archivo);
    if (pieza && pieza.usarBlanco) mini.canvas = miniatura(archivo).canvas;
    if (pieza) mini.canvas.className += ' color-foto-grande';
    el.appendChild(mini.canvas);
    el.appendChild(campo('Color', { type: 'text', name: 'color_nombre', 'class': 'color-nombre', maxlength: '40', placeholder: 'Ej. Rojo', required: '' }));
    el.appendChild(campo('Existencia inicial', { type: 'number', name: 'color_existencia', min: '0', step: 'any', placeholder: '0' }));
    if (pieza) el.appendChild(casillaBlanco(fila, pieza, mini.canvas));
    var quitar = document.createElement('button');
    quitar.type = 'button';
    quitar.className = 'link-action link-danger';
    quitar.textContent = 'Quitar';
    quitar.addEventListener('click', function () {
      filas.splice(filas.indexOf(fila), 1);
      el.remove();
      sincronizarArchivos();
    });
    el.appendChild(quitar);
    filas.push(fila);
    lista.appendChild(el);
    sugerir(fila, mini.color);
  }

  selector.value = '';
  selector.addEventListener('change', function () {
    Array.prototype.slice.call(selector.files).forEach(function (a) { agregarFila(a); });
    sincronizarArchivos();
  });

  // Recortes que llegan de "Desde una foto de varios" (admin-separar-foto.js).
  form.addEventListener('articulo:fotos', function (e) {
    e.detail.forEach(function (p) { agregarFila(p); });
    sincronizarArchivos();
  });

  var btnExistente = document.getElementById('btnExistente');
  if (btnExistente) {
    var existentes = document.getElementById('coloresExistentes');
    btnExistente.addEventListener('click', function () {
      existentes.appendChild(document.getElementById('tplExistente').content.cloneNode(true));
    });
    existentes.addEventListener('click', function (e) {
      if (e.target.classList.contains('color-quitar')) e.target.closest('.color-fila').remove();
    });
  }

  // Se comprueba antes de enviar porque, si el servidor rechaza el formulario,
  // el navegador obliga a elegir las fotos otra vez.
  function problema() {
    var nombres = Array.prototype.map.call(form.querySelectorAll('.color-nombre'), function (i) {
      return i.value.trim().replace(/\s+/g, ' ');
    });
    if (!nombres.length) return 'Agrega al menos una foto con su color.';
    var vistos = {};
    for (var i = 0; i < nombres.length; i++) {
      if (!nombres[i]) return 'Escribe el color de cada foto.';
      var clave = nombres[i].toLowerCase();
      if (Object.prototype.hasOwnProperty.call(vistos, clave)) return 'El color «' + nombres[i] + '» está repetido.';
      vistos[clave] = true;
    }
    return '';
  }

  var enviado = false;
  form.addEventListener('submit', function (e) {
    if (enviado) { e.preventDefault(); return; }
    var texto = problema();
    aviso.textContent = texto;
    aviso.hidden = !texto;
    if (texto) { e.preventDefault(); return; }
    enviado = true;
    guardar.disabled = true;
    guardar.textContent = 'Guardando…';
  });
  // Al volver con "atrás" el navegador puede restaurar el botón deshabilitado.
  window.addEventListener('pageshow', function () {
    enviado = false;
    guardar.disabled = false;
    guardar.textContent = 'Guardar artículo';
  });
})();
