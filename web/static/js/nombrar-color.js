// Sugiere el nombre del color de un artículo a partir de su foto. Recibe los
// píxeles (como los de getImageData) y no usa nada del navegador.
//
// Pasos: tomar de las orillas el color del fondo, quedarse con lo que se le
// diferencia, darle nombre a cada píxel y quedarse con el que más se repite.
(function (global) {
  // Los tonos de una misma familia no convierten una pieza en "Multicolor": un
  // azul con sombras tiene píxeles de "Azul" y de "Azul marino".
  var FAMILIA = {
    'Rojo': 'rojo', 'Vino': 'rojo',
    'Rosa': 'rosa', 'Fucsia': 'rosa',
    'Naranja': 'amarillo', 'Café': 'cafe', 'Beige': 'cafe',
    'Amarillo': 'amarillo', 'Verde': 'verde',
    'Turquesa': 'azul', 'Celeste': 'azul', 'Azul': 'azul', 'Azul marino': 'azul',
    'Morado': 'morado', 'Lila': 'morado',
    'Blanco': 'blanco', 'Gris': 'gris', 'Negro': 'negro'
  };

  function nombreDe(r, g, b) {
    var max = Math.max(r, g, b), min = Math.min(r, g, b), c = max - min;
    var v = max / 255, s = max ? c / max : 0, h = 0;
    if (c) {
      if (max === r) h = 60 * ((g - b) / c);
      else if (max === g) h = 60 * ((b - r) / c + 2);
      else h = 60 * ((r - g) / c + 4);
      if (h < 0) h += 360;
    }
    if (v < 0.2) return 'Negro';
    if (s >= 0.12 && s < 0.45 && v > 0.55 && h >= 18 && h < 55) return 'Beige';
    if (s < 0.15 || c < 20) return v < 0.27 ? 'Negro' : v < 0.72 ? 'Gris' : 'Blanco';
    if (h < 12 || h >= 345) return v < 0.5 ? 'Vino' : (s < 0.6 && v > 0.7) ? 'Rosa' : 'Rojo';
    if (h < 39) return v < 0.65 ? 'Café' : 'Naranja';
    if (h < 68) return v < 0.55 ? (h < 48 ? 'Café' : 'Verde') : 'Amarillo';
    if (h < 165) return 'Verde';
    if (h < 193) return 'Turquesa';
    if (h < 255) {
      if (s < 0.55 && v > 0.7) return 'Celeste';
      return v < 0.45 ? 'Azul marino' : 'Azul';
    }
    if (h < 290) return (s < 0.45 && v > 0.65) ? 'Lila' : 'Morado';
    if (v < 0.5) return h < 320 ? 'Morado' : 'Vino';
    return s < 0.55 ? 'Rosa' : 'Fucsia';
  }

  function mediana(valores) {
    return valores.sort(function (a, b) { return a - b; })[valores.length >> 1];
  }

  function colorDelFondo(datos, ancho, alto) {
    var canales = [[], [], []];
    var tomar = function (x, y) {
      var i = (y * ancho + x) * 4;
      for (var n = 0; n < 3; n++) canales[n].push(datos[i + n]);
    };
    for (var x = 0; x < ancho; x++) { tomar(x, 0); tomar(x, alto - 1); }
    for (var y = 0; y < alto; y++) { tomar(0, y); tomar(ancho - 1, y); }
    return canales.map(mediana);
  }

  // Devuelve el nombre del color, o '' si no hay de dónde deducirlo.
  global.nombrarColor = function (datos, ancho, alto) {
    if (!ancho || !alto) return '';
    var f = colorDelFondo(datos, ancho, alto);
    var distinto = new Uint8Array(ancho * alto), total = 0, x, y, i;
    for (y = 0; y < alto; y++) {
      for (x = 0; x < ancho; x++) {
        i = (y * ancho + x) * 4;
        var r = datos[i], g = datos[i + 1], b = datos[i + 2];
        var oscuro = (f[0] + f[1] + f[2] - r - g - b) / 3;
        var tono = Math.max(Math.abs((r - g) - (f[0] - f[1])), Math.abs((g - b) - (f[1] - f[2])), Math.abs((r - b) - (f[0] - f[2])));
        if (tono > 24 || Math.abs(oscuro) > 48) { distinto[y * ancho + x] = 1; total++; }
      }
    }
    // Si casi nada se distingue de las orillas, la pieza es del color del fondo
    // o llena toda la foto: se mira el centro.
    var centro = total < ancho * alto * 0.05;
    var cuenta = {}, suma = 0;
    // El fondo es blanco: si en la foto se ve gris o amarillento, esa misma
    // falta de luz la tiene la pieza y se le devuelve. Con fondo oscuro no.
    var claro = (f[0] + f[1] + f[2]) / 3 > 140;
    var luz = f.map(function (v) { return claro ? Math.min(1.4, 235 / Math.max(1, v)) : 1; });
    for (y = 0; y < alto; y++) {
      for (x = 0; x < ancho; x++) {
        if (centro) {
          if (x < ancho * 0.3 || x > ancho * 0.7 || y < alto * 0.3 || y > alto * 0.7) continue;
        } else if (!distinto[y * ancho + x]) continue;
        i = (y * ancho + x) * 4;
        var nombre = nombreDe(Math.min(255, datos[i] * luz[0]), Math.min(255, datos[i + 1] * luz[1]), Math.min(255, datos[i + 2] * luz[2]));
        cuenta[nombre] = (cuenta[nombre] || 0) + 1;
        suma++;
      }
    }
    if (!suma) return '';

    var familias = {};
    Object.keys(cuenta).forEach(function (n) {
      var fam = familias[FAMILIA[n]] || (familias[FAMILIA[n]] = { total: 0, nombre: n });
      fam.total += cuenta[n];
      if (cuenta[n] > cuenta[fam.nombre]) fam.nombre = n;
    });
    var orden = Object.keys(familias).map(function (k) { return familias[k]; })
      .sort(function (a, b) { return b.total - a.total; });
    if (orden[0].total < suma * 0.38 && orden.length > 2) return 'Multicolor';
    return orden[0].nombre;
  };
})(typeof window !== 'undefined' ? window : globalThis);
