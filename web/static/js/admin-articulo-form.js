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
  function miniatura(archivo) {
    var canvas = document.createElement('canvas');
    canvas.className = 'color-foto';
    canvas.width = canvas.height = 160;
    createImageBitmap(archivo).then(function (img) {
      var lado = Math.min(img.width, img.height);
      canvas.getContext('2d').drawImage(img, (img.width - lado) / 2, (img.height - lado) / 2, lado, lado, 0, 0, 160, 160);
      img.close();
    }).catch(function () { /* el servidor dirá si no es una imagen válida */ });
    return canvas;
  }

  function agregarFila(archivo) {
    var el = document.createElement('div');
    el.className = 'color-fila';
    var fila = { archivo: archivo, el: el };
    el.appendChild(miniatura(archivo));
    el.appendChild(campo('Color', { type: 'text', name: 'color_nombre', 'class': 'color-nombre', maxlength: '40', placeholder: 'Ej. Rojo', required: '' }));
    el.appendChild(campo('Existencia inicial', { type: 'number', name: 'color_existencia', min: '0', step: 'any', placeholder: '0' }));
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
  }

  selector.value = '';
  selector.addEventListener('change', function () {
    Array.prototype.slice.call(selector.files).forEach(agregarFila);
    sincronizarArchivos();
  });

  // Recortes que llegan de "Desde una foto de varios" (admin-separar-foto.js).
  form.addEventListener('articulo:fotos', function (e) {
    e.detail.forEach(agregarFila);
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
