// "Fondo blanco" y "Restaurar original" para las fotos de productos. Usa la misma detección que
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

  function boton(clase, texto, activo) {
    var b = document.createElement('button');
    b.type = 'button';
    b.className = 'btn btn-ghost btn-chico ' + clase;
    b.textContent = texto;
    b.disabled = !activo;
    return b;
  }

  // «Fondo blanco» y «Restaurar original». preparar() devuelve una promesa que
  // es verdadera si se pudo quitar el fondo; alCambiar recibe cuál de las dos
  // versiones se quiere. Nada se guarda hasta enviar el formulario.
  function botones(usar, preparar, alCambiar) {
    var grupo = document.createElement('div');
    grupo.className = 'fondo-botones';
    var poner = boton('fondo-poner', 'Fondo blanco', !usar);
    var restaurar = boton('fondo-restaurar', 'Restaurar original', usar);
    var estado = document.createElement('small');
    estado.setAttribute('role', 'status');
    grupo.appendChild(poner);
    grupo.appendChild(restaurar);
    grupo.appendChild(estado);

    poner.addEventListener('click', function () {
      poner.disabled = true;
      pendientes++;
      estado.textContent = 'Quitando el fondo…';
      var fin = function (listo, mensaje) {
        pendientes--;
        if (!grupo.isConnected) return; // la foto ya se quitó o se cambió
        estado.textContent = mensaje;
        poner.disabled = listo;
        restaurar.disabled = !listo;
        if (listo) alCambiar(true);
      };
      // Se deja pintar el aviso antes de ponerse a calcular.
      setTimeout(function () {
        preparar().then(function (listo) {
          fin(listo, listo ? '' : 'No distinguí la pieza.');
        }).catch(function () { fin(false, 'No pude procesar la foto.'); });
      }, 30);
    });
    restaurar.addEventListener('click', function () {
      restaurar.disabled = true;
      poner.disabled = false;
      alCambiar(false);
    });
    return grupo;
  }

  // Botones para una foto. obtener() da una promesa con el archivo original y
  // "blanco" es la versión ya calculada, si la hay. alCambiar recibe el archivo
  // elegido y si es el de fondo blanco.
  function paraFoto(obtener, blanco, usar, alCambiar) {
    var original = null;
    var conseguir = function () {
      return obtener().then(function (a) { original = a; return a; });
    };
    if (usar) conseguir();
    return botones(usar, function () {
      return conseguir().then(function (a) {
        return blanco || conFondoBlanco(a).then(function (b) { blanco = b; return b; });
      }).then(Boolean);
    }, function (quiereBlanco) {
      if (quiereBlanco) return alCambiar(blanco, true);
      conseguir().then(function (a) { alCambiar(a, false); });
    });
  }

  window.fondoBlanco = {
    miniatura: miniatura,
    botones: botones,
    paraFoto: paraFoto,
    ocupado: function () { return pendientes > 0; }
  };
})();
