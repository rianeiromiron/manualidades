// Al guardar un producto nuevo pregunta si se quiere registrar la existencia
// inicial; si sí, la cantidad viaja en "existencia_inicial" y el servidor la
// registra como un ingreso (INGRESO INICIAL).
(function () {
  var form = document.getElementById('formProducto');
  if (!form) return;
  var guardar = document.getElementById('btnGuardar');
  var enviado = false;

  // Cada foto elegida se muestra con su casilla "Fondo blanco".
  var selector = document.getElementById('fotos');
  var vista = document.getElementById('fotosNuevas');
  var archivos = [];
  function sincronizar() {
    var dt = new DataTransfer();
    archivos.forEach(function (a) { dt.items.add(a); });
    selector.files = dt.files;
  }
  selector.value = '';
  selector.addEventListener('change', function () {
    archivos = Array.prototype.slice.call(selector.files);
    vista.textContent = '';
    archivos.forEach(function (original, i) {
      var figura = document.createElement('div');
      figura.className = 'sep-pieza';
      figura.appendChild(window.fondoBlanco.miniatura(original));
      var obtener = function () { return Promise.resolve(original); };
      figura.appendChild(window.fondoBlanco.paraFoto(obtener, null, false, function (archivo) {
        archivos[i] = archivo;
        figura.replaceChild(window.fondoBlanco.miniatura(archivo), figura.firstChild);
        sincronizar();
      }));
      vista.appendChild(figura);
    });
  });
  // Fotos ya guardadas: la versión en blanco viaja como reemplazo de esa foto.
  Array.prototype.forEach.call(document.querySelectorAll('input.foto-reemplazo'), function (input) {
    var item = input.closest('.foto-item');
    var guardada = item.querySelector('img');
    var vista = null;
    var obtener = function () {
      return fetch(guardada.src).then(function (r) {
        if (!r.ok) throw new Error('sin foto');
        return r.blob();
      }).then(function (b) { return new File([b], 'foto.jpg', { type: b.type }); });
    };
    input.value = '';
    item.appendChild(window.fondoBlanco.paraFoto(obtener, null, false, function (archivo, blanco) {
      var dt = new DataTransfer();
      if (blanco) dt.items.add(archivo);
      input.files = dt.files;
      if (vista) vista.remove();
      vista = null;
      guardada.hidden = blanco;
      if (blanco) {
        vista = window.fondoBlanco.miniatura(archivo);
        item.insertBefore(vista, guardada);
      }
    }));
  });

  // Guardar a medio proceso enviaría la foto sin cambiar.
  form.addEventListener('submit', function (e) {
    if (!window.fondoBlanco.ocupado()) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    vista.scrollIntoView({ block: 'center' });
  }, true);

  // Al volver con "atrás" el navegador puede restaurar el botón deshabilitado.
  window.addEventListener('pageshow', function () {
    enviado = false;
    guardar.disabled = false;
    guardar.textContent = "Guardar producto";
  });

  var dlg = document.getElementById('dlgExistencia');
  var campo = document.getElementById('existenciaInicial');
  if (!dlg || !campo || typeof dlg.showModal !== 'function') {
    // Edición: solo evitar el doble envío.
    form.addEventListener('submit', function (e) {
      if (enviado) { e.preventDefault(); return; }
      enviado = true;
      guardar.disabled = true;
      guardar.textContent = "Guardando…";
    });
    return;
  }
  var cantidad = document.getElementById('dlgCantidad');
  var confirmado = false;

  form.addEventListener('submit', function (e) {
    if (confirmado) return;
    e.preventDefault();
    cantidad.value = '';
    if (!dlg.open) dlg.showModal();
    cantidad.focus();
  });

  function enviar() {
    if (enviado) return;
    enviado = true;
    confirmado = true;
    guardar.disabled = true;
    guardar.textContent = "Guardando…";
    ['dlgSi', 'dlgNo', 'dlgCancelar'].forEach(function (id) {
      document.getElementById(id).disabled = true;
    });
    dlg.close();
    form.submit();
  }

  document.getElementById('dlgSi').addEventListener('click', function () {
    var n = parseFloat(cantidad.value);
    if (!(n > 0)) { cantidad.focus(); return; }
    campo.value = String(n);
    enviar();
  });
  document.getElementById('dlgNo').addEventListener('click', function () {
    campo.value = '';
    enviar();
  });
  document.getElementById('dlgCancelar').addEventListener('click', function () { dlg.close(); });
})();
