// "Fondo blanco" para una foto de un solo artículo. Usa la misma detección que
// separar-piezas.js; todo ocurre en el navegador y solo se envía la versión
// elegida.
(function () {
  var LADO_FINAL = 1600, LADO_MASCARA = 1200;
  var pendientes = 0; // fotos que se están procesando

  function lienzoDe(img, lado) {
    var k = Math.min(1, lado / Math.max(img.width, img.height));
    var c = document.createElement('canvas');
    c.width = Math.max(1, Math.round(img.width * k));
    c.height = Math.max(1, Math.round(img.height * k));
    var ctx = c.getContext('2d');
    ctx.fillStyle = '#fff'; // lo transparente cuenta como blanco
    ctx.fillRect(0, 0, c.width, c.height);
    ctx.drawImage(img, 0, 0, c.width, c.height);
    return c;
  }

  // Devuelve la foto con el fondo en blanco, o null si no distingue la pieza.
  function conFondoBlanco(archivo) {
    return createImageBitmap(archivo).then(function (img) {
      var chico = lienzoDe(img, LADO_MASCARA), w = chico.width, h = chico.height;
      var datos = chico.getContext('2d').getImageData(0, 0, w, h).data;
      var alfa = window.alfaDeRecuadro(window.mascaraPiezas(datos, w, h), w, 0, 0, w, h);
      var final = lienzoDe(img, LADO_FINAL);
      img.close();
      if (!alfa) return null;
      var silueta = document.createElement('canvas');
      silueta.width = w;
      silueta.height = h;
      var pixeles = silueta.getContext('2d').createImageData(w, h);
      for (var i = 0; i < alfa.length; i++) pixeles.data[i * 4 + 3] = alfa[i];
      silueta.getContext('2d').putImageData(pixeles, 0, 0);
      var ctx = final.getContext('2d');
      ctx.globalCompositeOperation = 'destination-in';
      ctx.drawImage(silueta, 0, 0, final.width, final.height);
      ctx.globalCompositeOperation = 'destination-over';
      ctx.fillStyle = '#fff';
      ctx.fillRect(0, 0, final.width, final.height);
      return new Promise(function (listo, fallo) {
        final.toBlob(function (blob) {
          if (!blob) return fallo(new Error('sin imagen'));
          listo(new File([blob], archivo.name.replace(/\.[^.]*$/, '') + '.jpg', { type: 'image/jpeg' }));
        }, 'image/jpeg', 0.92);
      });
    });
  }

  // La miniatura muestra la foto entera (para revisar las orillas) en un canvas:
  // la política de seguridad del sitio no permite imágenes blob: ni data:.
  function miniatura(archivo) {
    var canvas = document.createElement('canvas');
    canvas.className = 'color-foto color-foto-grande';
    canvas.width = canvas.height = 320;
    createImageBitmap(archivo).then(function (img) {
      var k = 320 / Math.max(img.width, img.height), w = img.width * k, h = img.height * k;
      canvas.getContext('2d').drawImage(img, (320 - w) / 2, (320 - h) / 2, w, h);
      img.close();
    }).catch(function () { /* el servidor dirá si no es una imagen válida */ });
    return canvas;
  }

  // Casilla para una foto {original, blanco, usar}; "blanco" se calcula la
  // primera vez que se marca. alCambiar recibe el archivo que hay que enviar.
  function casilla(foto, alCambiar) {
    var etiqueta = document.createElement('label');
    etiqueta.className = 'checkbox-row color-blanco';
    var marca = document.createElement('input');
    marca.type = 'checkbox';
    marca.checked = !!foto.usar;
    var texto = document.createElement('span');
    texto.textContent = 'Fondo blanco';
    etiqueta.appendChild(marca);
    etiqueta.appendChild(texto);

    function aplicar() {
      foto.usar = marca.checked;
      alCambiar(marca.checked ? foto.blanco : foto.original);
    }
    marca.addEventListener('change', function () {
      if (!marca.checked || foto.blanco) return aplicar();
      marca.disabled = true;
      pendientes++;
      texto.textContent = 'Quitando el fondo…';
      var fin = function (blanco, mensaje) {
        pendientes--;
        marca.disabled = false;
        texto.textContent = mensaje;
        foto.blanco = blanco;
        if (!blanco) marca.checked = false;
        aplicar();
      };
      // Se deja pintar el aviso antes de ponerse a calcular.
      setTimeout(function () {
        conFondoBlanco(foto.original).then(function (blanco) {
          fin(blanco, blanco ? 'Fondo blanco' : 'No distinguí la pieza');
        }).catch(function () { fin(null, 'No pude procesar la foto'); });
      }, 30);
    });
    return etiqueta;
  }

  window.fondoBlanco = {
    miniatura: miniatura,
    casilla: casilla,
    ocupado: function () { return pendientes > 0; }
  };
})();
