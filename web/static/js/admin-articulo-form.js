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
  // acumuladas para que viajen en el mismo orden que las filas en la página.
  function sincronizarArchivos() {
    filas.sort(function (a, b) {
      return a.el.compareDocumentPosition(b.el) & Node.DOCUMENT_POSITION_FOLLOWING ? -1 : 1;
    });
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

  // El color que se le ve a la foto (promesa).
  function colorDe(archivo) {
    return createImageBitmap(archivo).then(function (img) {
      // Se usa la foto completa, en chico.
      var k = Math.min(1, 160 / Math.max(img.width, img.height));
      var c = document.createElement('canvas');
      c.width = Math.max(1, Math.round(img.width * k));
      c.height = Math.max(1, Math.round(img.height * k));
      var ctx = c.getContext('2d');
      ctx.drawImage(img, 0, 0, c.width, c.height);
      img.close();
      return window.nombrarColor(ctx.getImageData(0, 0, c.width, c.height).data, c.width, c.height);
    }).catch(function () { return ''; /* el servidor dirá si no es una imagen válida */ });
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

  // Llega un archivo elegido o una pieza recortada, que ya trae su versión con
  // fondo blanco.
  function agregarFila(entrada, contenedor) {
    var foto = entrada.original
      ? { original: entrada.original, blanco: entrada.blanco, usar: entrada.usarBlanco }
      : { original: entrada, blanco: null, usar: false };
    var el = document.createElement('div');
    el.className = 'color-fila';
    var fila = { archivo: foto.usar ? foto.blanco : foto.original, el: el };
    var canvas = window.fondoBlanco.miniatura(fila.archivo);
    el.appendChild(canvas);
    el.appendChild(campo('Color', { type: 'text', name: 'color_nombre', 'class': 'color-nombre', maxlength: '40', placeholder: 'Ej. Rojo', required: '' }));
    el.appendChild(campo('Existencia inicial', { type: 'number', name: 'color_existencia', min: '0', step: 'any', placeholder: '0' }));
    var original = function () { return Promise.resolve(foto.original); };
    el.appendChild(window.fondoBlanco.paraFoto(original, foto.blanco, foto.usar, function (archivo) {
      fila.archivo = archivo;
      var nuevo = window.fondoBlanco.miniatura(archivo);
      el.replaceChild(nuevo, canvas);
      canvas = nuevo;
      sincronizarArchivos();
    }));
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
    (contenedor || lista).appendChild(el);
    // El color se deduce siempre de la foto original.
    sugerir(fila, colorDe(foto.original));
  }

  selector.value = '';
  selector.addEventListener('change', function () {
    Array.prototype.slice.call(selector.files).forEach(function (a) { agregarFila(a); });
    sincronizarArchivos();
  });

  // Recortes que llegan de "Desde una foto de varios" (admin-separar-foto.js).
  form.addEventListener('articulo:fotos', function (e) {
    e.detail.piezas.forEach(function (p) { agregarFila(p, e.detail.contenedor); });
    sincronizarArchivos();
  });

  // En los colores que ya existen, los botones actúan sobre la foto nueva, si se
  // eligió una con "Cambiar foto", o sobre la que está guardada.
  Array.prototype.forEach.call(form.querySelectorAll('input.color-cambio'), function (input) {
    var fila = input.closest('.color-fila');
    var guardada = fila.querySelector('img.color-foto');
    var panel = document.createElement('div');
    panel.className = 'sep-pieza';
    fila.insertBefore(panel, input.parentNode.nextSibling);

    function poner(archivo) {
      var dt = new DataTransfer();
      if (archivo) dt.items.add(archivo);
      input.files = dt.files;
    }
    function armar(elegida) {
      panel.textContent = '';
      if (!elegida && !guardada) return;
      var vista = null;
      var mostrar = function (archivo) {
        if (vista) vista.remove();
        vista = archivo && window.fondoBlanco.miniatura(archivo);
        if (vista) panel.insertBefore(vista, panel.firstChild);
      };
      var obtener = function () {
        if (elegida) return Promise.resolve(elegida);
        return fetch(guardada.src).then(function (r) {
          if (!r.ok) throw new Error('sin foto');
          return r.blob();
        }).then(function (b) { return new File([b], 'foto.jpg', { type: b.type }); });
      };
      mostrar(elegida);
      panel.appendChild(window.fondoBlanco.paraFoto(obtener, null, false, function (archivo, blanco) {
        // Restaurar la guardada es, simplemente, no enviar ninguna.
        var enviar = blanco || elegida ? archivo : null;
        poner(enviar);
        mostrar(enviar);
      }));
    }
    input.value = '';
    input.addEventListener('change', function () { armar(input.files[0] || null); });
    armar(null);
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
    if (window.fondoBlanco.ocupado()) return 'Espera a que termine de quitarse el fondo.';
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
