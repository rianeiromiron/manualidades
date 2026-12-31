// "Desde una foto de varios": parte una foto en una pieza por artículo, deja
// revisar y corregir los recuadros y, al aceptar, entrega cada recorte al
// formulario del artículo como si fuera una foto por color. Todo ocurre en el
// navegador; la foto original nunca se envía.
(function () {
  var raiz = document.getElementById('separador');
  var form = document.getElementById('formArticulo');
  if (!raiz || !form) return;
  var $ = function (id) { return document.getElementById(id); };
  var selector = $('fotoGrupo'), zona = $('sepZona'), estado = $('sepEstado');
  var lienzo = $('sepLienzo'), recortes = $('sepRecortes');
  var btnAceptar = $('sepAceptar'), btnCorregir = $('sepCorregir'), btnQuitar = $('sepQuitar');

  var LADO_ANALISIS = 600, LADO_VISTA = 900, LADO_RECORTE = 1600, LADO_MASCARA = 1200;
  var mascara = null;    // qué es pieza en la foto actual; se calcula si se pide
  var foto = null;       // ImageBitmap original
  var cajas = [];        // {x, y, w, h} en píxeles de la foto original
  var elegida = null;    // recuadro seleccionado al corregir
  var corrigiendo = false;
  var arrastre = null;
  var tanda = 0;         // para descartar lecturas de una foto ya cambiada
  var pendientes = [];   // fotos elegidas que faltan por revisar
  var total = 0, actual = 0, agregadas = 0;
  var antes = '';        // lo que pasó con la foto anterior
  var abriendo = false;

  function lienzoDe(ancho, alto) {
    var c = document.createElement('canvas');
    c.width = ancho;
    c.height = alto;
    return c;
  }

  function detectar() {
    var k = Math.min(1, LADO_ANALISIS / Math.max(foto.width, foto.height));
    var c = lienzoDe(Math.round(foto.width * k), Math.round(foto.height * k));
    var ctx = c.getContext('2d');
    ctx.drawImage(foto, 0, 0, c.width, c.height);
    var datos = ctx.getImageData(0, 0, c.width, c.height).data;
    return window.separarPiezas(datos, c.width, c.height).map(function (r) {
      return { x: r.x / k, y: r.y / k, w: r.w / k, h: r.h / k };
    });
  }

  // Píxeles de la foto por cada píxel que se ve en pantalla.
  function escalaPantalla() {
    return foto.width / (lienzo.getBoundingClientRect().width || lienzo.width);
  }

  function dibujar() {
    var k = lienzo.width / foto.width;
    var ctx = lienzo.getContext('2d');
    ctx.drawImage(foto, 0, 0, lienzo.width, lienzo.height);
    var px = lienzo.width / (lienzo.getBoundingClientRect().width || lienzo.width);
    ctx.font = 'bold ' + Math.round(16 * px) + 'px sans-serif';
    ctx.textBaseline = 'top';
    cajas.forEach(function (r, i) {
      var color = r === elegida ? '#d6336c' : '#1d4ed8';
      ctx.lineWidth = 3 * px;
      ctx.strokeStyle = color;
      ctx.strokeRect(r.x * k, r.y * k, r.w * k, r.h * k);
      ctx.fillStyle = color;
      ctx.fillRect(r.x * k, r.y * k, 24 * px, 22 * px);
      ctx.fillStyle = '#fff';
      ctx.fillText(String(i + 1), r.x * k + 5 * px, r.y * k + 3 * px);
      if (r === elegida) {
        ctx.fillStyle = color;
        esquinas(r).forEach(function (e) { ctx.fillRect(e.x * k - 7 * px, e.y * k - 7 * px, 14 * px, 14 * px); });
      }
    });
  }

  function mascaraDeFoto() {
    if (mascara) return mascara;
    var k = Math.min(1, LADO_MASCARA / Math.max(foto.width, foto.height));
    var c = lienzoDe(Math.round(foto.width * k), Math.round(foto.height * k));
    var ctx = c.getContext('2d');
    ctx.drawImage(foto, 0, 0, c.width, c.height);
    var marca = window.mascaraPiezas(ctx.getImageData(0, 0, c.width, c.height).data, c.width, c.height);
    mascara = { marca: marca, ancho: c.width, alto: c.height, k: k };
    return mascara;
  }

  // Borra del recorte lo que no es pieza. Devuelve false si no encontró pieza.
  function quitarFondo(pieza, r) {
    var m = mascaraDeFoto();
    var x = Math.min(m.ancho - 1, Math.round(r.x * m.k)), y = Math.min(m.alto - 1, Math.round(r.y * m.k));
    var w = Math.max(1, Math.min(m.ancho - x, Math.round(r.w * m.k))), h = Math.max(1, Math.min(m.alto - y, Math.round(r.h * m.k)));
    var alfa = window.alfaDeRecuadro(m.marca, m.ancho, x, y, w, h);
    if (!alfa) return false;
    var silueta = lienzoDe(w, h);
    var ctx = silueta.getContext('2d');
    var pixeles = ctx.createImageData(w, h);
    for (var i = 0; i < alfa.length; i++) pixeles.data[i * 4 + 3] = alfa[i];
    ctx.putImageData(pixeles, 0, 0);
    var destino = pieza.getContext('2d');
    destino.globalCompositeOperation = 'destination-in';
    destino.drawImage(silueta, 0, 0, pieza.width, pieza.height);
    destino.globalCompositeOperation = 'source-over';
    return true;
  }

  // El recorte es cuadrado y se rellena con el color del fondo que lo rodea (o
  // con blanco, si se pide quitar el fondo), para que la tienda no le corte los
  // lados a una pieza alargada.
  function recortar(r, lado, blanco) {
    var mayor = Math.max(r.w, r.h);
    var k = Math.min(1, lado / mayor);
    var c = lienzoDe(Math.max(1, Math.round(mayor * k)), Math.max(1, Math.round(mayor * k)));
    var w = Math.max(1, Math.round(r.w * k)), h = Math.max(1, Math.round(r.h * k));
    var pieza = lienzoDe(w, h);
    var p = pieza.getContext('2d');
    p.drawImage(foto, r.x, r.y, r.w, r.h, 0, 0, w, h);
    var ctx = c.getContext('2d');
    var relleno = colorDeOrilla(p.getImageData(0, 0, w, h).data, w, h);
    ctx.fillStyle = blanco && quitarFondo(pieza, r) ? '#fff' : relleno;
    ctx.fillRect(0, 0, c.width, c.height);
    ctx.drawImage(pieza, Math.round((c.width - w) / 2), Math.round((c.height - h) / 2));
    return c;
  }

  function colorDeOrilla(datos, w, h) {
    var canales = [[], [], []];
    var tomar = function (x, y) {
      var i = (y * w + x) * 4;
      for (var n = 0; n < 3; n++) canales[n].push(datos[i + n]);
    };
    for (var x = 0; x < w; x++) { tomar(x, 0); tomar(x, h - 1); }
    for (var y = 0; y < h; y++) { tomar(0, y); tomar(w - 1, y); }
    return 'rgb(' + canales.map(function (v) {
      return v.sort(function (a, b) { return a - b; })[v.length >> 1];
    }).join(',') + ')';
  }

  function actualizar() {
    dibujar();
    recortes.textContent = '';
    cajas.forEach(function (r) { recortes.appendChild(vistaPrevia(r)); });
    var n = cajas.length;
    estado.textContent = prefijo() + (corrigiendo
      ? 'Toca un recuadro para moverlo, cambiar su tamaño (desde una esquina) o quitarlo. Arrastra sobre la foto para dibujar uno nuevo.'
      : n ? 'Encontré ' + n + (n === 1 ? ' pieza' : ' piezas') + '. ¿Aceptas esta separación?'
        : 'No encontré piezas. Toca «Corregir» y dibuja un recuadro sobre cada una.');
    btnAceptar.disabled = !n;
    btnAceptar.textContent = 'Aceptar';
    btnCorregir.textContent = corrigiendo ? 'Terminar de corregir' : 'Corregir';
    btnQuitar.hidden = !corrigiendo;
    btnQuitar.disabled = !elegida;
    lienzo.classList.toggle('corrigiendo', corrigiendo);
  }

  // Miniatura de una pieza con su casilla para dejar el fondo blanco.
  function vistaPrevia(r) {
    var figura = document.createElement('div');
    figura.className = 'sep-pieza';
    var mini = function () {
      var c = recortar(r, 240, r.blanco);
      c.className = 'sep-recorte';
      return c;
    };
    var etiqueta = document.createElement('label');
    etiqueta.className = 'checkbox-row';
    var casilla = document.createElement('input');
    casilla.type = 'checkbox';
    casilla.checked = !!r.blanco;
    var texto = document.createElement('span');
    texto.textContent = 'Fondo blanco';
    etiqueta.appendChild(casilla);
    etiqueta.appendChild(texto);
    casilla.addEventListener('change', function () {
      r.blanco = casilla.checked;
      figura.replaceChild(mini(), figura.firstChild);
    });
    figura.appendChild(mini());
    figura.appendChild(etiqueta);
    return figura;
  }

  function prefijo() {
    return antes + (total > 1 ? 'Foto ' + actual + ' de ' + total + '. ' : '');
  }

  function cuantas(n) { return n + (n === 1 ? ' pieza' : ' piezas'); }

  function limpiar() {
    tanda++;
    if (foto) foto.close();
    foto = null;
    mascara = null;
    abriendo = false;
    cajas = [];
    elegida = null;
    corrigiendo = false;
    zona.hidden = true;
    recortes.textContent = '';
    $('articuloAviso').hidden = true;
  }

  // Pasa a la siguiente foto elegida; si no quedan, resume lo agregado.
  function siguiente(previo) {
    limpiar();
    var archivo = pendientes.shift();
    if (!archivo) {
      estado.textContent = (previo || '') + (agregadas
        ? 'Listo: agregué ' + cuantas(agregadas) + ' abajo. Revisa el color sugerido y escribe la existencia de cada una. Puedes elegir más fotos.'
        : '');
      return;
    }
    actual++;
    abriendo = true;
    antes = previo || '';
    estado.textContent = prefijo() + 'Separando las piezas…';
    var esta = tanda;
    createImageBitmap(archivo).then(function (img) {
      if (esta !== tanda) { img.close(); return; }
      foto = img;
      var k = Math.min(1, LADO_VISTA / Math.max(img.width, img.height));
      lienzo.width = Math.round(img.width * k);
      lienzo.height = Math.round(img.height * k);
      zona.hidden = false;
      // Se deja pintar el aviso antes de ponerse a calcular.
      setTimeout(function () {
        if (esta !== tanda) return;
        cajas = detectar();
        actualizar();
      }, 30);
    }).catch(function () {
      if (esta === tanda) siguiente('No pude abrir «' + archivo.name + '»: usa una imagen JPG, PNG o WebP. ');
    });
  }

  selector.addEventListener('change', function () {
    var elegidas = Array.prototype.slice.call(selector.files);
    selector.value = '';
    if (!elegidas.length) return;
    pendientes = elegidas;
    total = elegidas.length;
    actual = 0;
    agregadas = 0;
    siguiente('');
  });

  btnCorregir.addEventListener('click', function () {
    corrigiendo = !corrigiendo;
    elegida = null;
    actualizar();
  });
  btnQuitar.addEventListener('click', function () {
    cajas.splice(cajas.indexOf(elegida), 1);
    elegida = null;
    actualizar();
  });
  $('sepCancelar').addEventListener('click', function () { siguiente(''); });

  btnAceptar.addEventListener('click', function () {
    var esta = tanda, n = cajas.length;
    btnAceptar.disabled = true;
    btnAceptar.textContent = 'Recortando…';
    var sello = Date.now();
    var archivoDe = function (lienzoFinal, nombre) {
      return new Promise(function (listo, fallo) {
        lienzoFinal.toBlob(function (blob) {
          if (!blob) return fallo(new Error('sin recorte'));
          listo(new File([blob], nombre, { type: 'image/jpeg' }));
        }, 'image/jpeg', 0.92);
      });
    };
    Promise.all(cajas.map(function (r, i) {
      var nombre = 'pieza-' + sello + '-' + (i + 1) + '.jpg';
      return Promise.all([
        archivoDe(recortar(r, LADO_RECORTE), nombre),
        archivoDe(recortar(r, LADO_RECORTE, true), nombre)
      ]).then(function (v) { return { original: v[0], blanco: v[1], usarBlanco: !!r.blanco }; });
    })).then(function (piezas) {
      if (esta !== tanda) return;
      form.dispatchEvent(new CustomEvent('articulo:fotos', { detail: piezas }));
      agregadas += n;
      siguiente(pendientes.length ? 'Agregué ' + cuantas(n) + ' abajo. ' : '');
    }).catch(function () {
      if (esta !== tanda) return;
      actualizar();
      estado.textContent = 'No pude recortar las piezas. Intenta de nuevo.';
    });
  });

  // ---- Corregir los recuadros con el dedo o el ratón ----
  function esquinas(r) {
    return [
      { x: r.x, y: r.y, ox: r.x + r.w, oy: r.y + r.h },
      { x: r.x + r.w, y: r.y, ox: r.x, oy: r.y + r.h },
      { x: r.x, y: r.y + r.h, ox: r.x + r.w, oy: r.y },
      { x: r.x + r.w, y: r.y + r.h, ox: r.x, oy: r.y }
    ];
  }

  function punto(e) {
    var marco = lienzo.getBoundingClientRect(), k = escalaPantalla();
    return {
      x: Math.min(foto.width, Math.max(0, (e.clientX - marco.left) * k)),
      y: Math.min(foto.height, Math.max(0, (e.clientY - marco.top) * k))
    };
  }

  lienzo.addEventListener('pointerdown', function (e) {
    if (!corrigiendo || !foto) return;
    e.preventDefault();
    lienzo.setPointerCapture(e.pointerId);
    var p = punto(e), cerca = 22 * escalaPantalla();
    var esquina = elegida && esquinas(elegida).filter(function (q) {
      return Math.abs(q.x - p.x) < cerca && Math.abs(q.y - p.y) < cerca;
    })[0];
    if (esquina) {
      arrastre = { caja: elegida, fijo: { x: esquina.ox, y: esquina.oy } };
      return;
    }
    // El último dibujado queda encima.
    var tocada = cajas.slice().reverse().filter(function (r) {
      return p.x >= r.x && p.x <= r.x + r.w && p.y >= r.y && p.y <= r.y + r.h;
    })[0];
    if (tocada) {
      elegida = tocada;
      arrastre = { caja: tocada, dx: p.x - tocada.x, dy: p.y - tocada.y };
    } else {
      elegida = { x: p.x, y: p.y, w: 0, h: 0 };
      cajas.push(elegida);
      arrastre = { caja: elegida, fijo: p, nueva: true };
    }
    dibujar();
  });

  lienzo.addEventListener('pointermove', function (e) {
    if (!arrastre) return;
    var p = punto(e), r = arrastre.caja;
    if (arrastre.fijo) {
      r.x = Math.min(p.x, arrastre.fijo.x);
      r.y = Math.min(p.y, arrastre.fijo.y);
      r.w = Math.abs(p.x - arrastre.fijo.x);
      r.h = Math.abs(p.y - arrastre.fijo.y);
    } else {
      r.x = Math.min(foto.width - r.w, Math.max(0, p.x - arrastre.dx));
      r.y = Math.min(foto.height - r.h, Math.max(0, p.y - arrastre.dy));
    }
    dibujar();
  });

  function soltar() {
    if (!arrastre) return;
    var r = arrastre.caja, minimo = 24 * escalaPantalla();
    // Un toque fuera de todo no deja un recuadro diminuto.
    if (r.w < minimo || r.h < minimo) {
      cajas.splice(cajas.indexOf(r), 1);
      elegida = null;
    }
    arrastre = null;
    actualizar();
  }
  lienzo.addEventListener('pointerup', soltar);
  lienzo.addEventListener('pointercancel', soltar);

  // Guardar con una separación sin aceptar perdería esas piezas sin avisar.
  form.addEventListener('submit', function (e) {
    if (!foto && !abriendo) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    var aviso = $('articuloAviso');
    aviso.textContent = 'Falta aceptar o cancelar la separación de la foto.';
    aviso.hidden = false;
  }, true);
})();
