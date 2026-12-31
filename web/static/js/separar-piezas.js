// Encuentra las piezas de una foto de varios artículos sobre un fondo claro.
// Recibe los píxeles (como los de getImageData) y devuelve un recuadro por
// pieza, en orden de lectura. No usa nada del navegador.
//
// Pasos: calcular cómo es el fondo en cada punto (la luz nunca es pareja),
// marcar lo que se le diferencia, limpiar la marca, juntar los píxeles vecinos
// y descartar lo que es demasiado pequeño (el precio escrito a mano) o es una
// franja pegada a la orilla (la mesa, la ropa).
(function (global) {
  // Ajusta canal(x, y) = a + bx + cy + dx² + ey² + fxy sobre los puntos marcados
  // como fondo, por mínimos cuadrados.
  function ajustar(puntos, canal) {
    var A = [], b = [0, 0, 0, 0, 0, 0], i, j, k;
    for (i = 0; i < 6; i++) A.push([0, 0, 0, 0, 0, 0]);
    puntos.forEach(function (p) {
      var f = base(p.x, p.y);
      for (i = 0; i < 6; i++) {
        b[i] += f[i] * p.c[canal];
        for (j = 0; j < 6; j++) A[i][j] += f[i] * f[j];
      }
    });
    for (i = 0; i < 6; i++) A[i][i] += 1e-6;
    for (i = 0; i < 6; i++) {
      for (k = i + 1; k < 6; k++) {
        var m = A[k][i] / A[i][i];
        for (j = i; j < 6; j++) A[k][j] -= m * A[i][j];
        b[k] -= m * b[i];
      }
    }
    var x = [0, 0, 0, 0, 0, 0];
    for (i = 5; i >= 0; i--) {
      var s = b[i];
      for (j = i + 1; j < 6; j++) s -= A[i][j] * x[j];
      x[i] = s / A[i][i];
    }
    return x;
  }

  function base(x, y) { return [1, x, y, x * x, y * y, x * y]; }

  function evaluar(q, x, y) {
    return q[0] + q[1] * x + q[2] * y + q[3] * x * x + q[4] * y * y + q[5] * x * y;
  }

  // Un píxel es pieza si cambia de color respecto al fondo o es bastante más
  // oscuro. Las sombras suaves y los brillos (más claros) no cuentan.
  function esPieza(r, g, b, fr, fg, fb) {
    var oscuro = (fr + fg + fb - r - g - b) / 3;
    var color = Math.max(Math.abs((r - g) - (fr - fg)), Math.abs((g - b) - (fg - fb)), Math.abs((r - b) - (fr - fb)));
    return color > 24 || oscuro > 48;
  }

  function marcar(datos, ancho, alto) {
    var paso = Math.max(1, Math.round(Math.max(ancho, alto) / 120));
    var muestras = [], x, y, i;
    for (y = 0; y < alto; y += paso) {
      for (x = 0; x < ancho; x += paso) {
        i = (y * ancho + x) * 4;
        muestras.push({ x: x / ancho - 0.5, y: y / alto - 0.5, c: [datos[i], datos[i + 1], datos[i + 2]] });
      }
    }
    // Para empezar, el fondo son los puntos claros; después se refina con lo que
    // se parece al fondo calculado.
    var luz = function (p) { return p.c[0] + p.c[1] + p.c[2]; };
    var orden = muestras.map(luz).sort(function (a, b) { return a - b; });
    var claro = orden[Math.floor(orden.length * 0.75)];
    var fondo = muestras.filter(function (p) { return luz(p) > claro - 90; });
    var q;
    for (var vuelta = 0; vuelta < 4; vuelta++) {
      q = [ajustar(fondo, 0), ajustar(fondo, 1), ajustar(fondo, 2)];
      var siguiente = muestras.filter(function (p) {
        return !esPieza(p.c[0], p.c[1], p.c[2], evaluar(q[0], p.x, p.y), evaluar(q[1], p.x, p.y), evaluar(q[2], p.x, p.y));
      });
      if (siguiente.length < muestras.length * 0.1) break;
      fondo = siguiente;
    }
    var marca = new Uint8Array(ancho * alto);
    for (y = 0; y < alto; y++) {
      var ny = y / alto - 0.5;
      for (x = 0; x < ancho; x++) {
        var nx = x / ancho - 0.5;
        i = (y * ancho + x) * 4;
        if (esPieza(datos[i], datos[i + 1], datos[i + 2], evaluar(q[0], nx, ny), evaluar(q[1], nx, ny), evaluar(q[2], nx, ny))) {
          marca[y * ancho + x] = 1;
        }
      }
    }
    return marca;
  }

  // Con valor = 1 engorda la marca; con valor = 0 la adelgaza.
  function extender(marca, ancho, alto, radio, valor) {
    var paso = function (origen, horizontal) {
      var salida = new Uint8Array(origen);
      for (var y = 0; y < alto; y++) {
        for (var x = 0; x < ancho; x++) {
          for (var d = -radio; d <= radio; d++) {
            var xx = horizontal ? x + d : x, yy = horizontal ? y : y + d;
            if (xx < 0 || yy < 0 || xx >= ancho || yy >= alto) continue;
            if (origen[yy * ancho + xx] === valor) { salida[y * ancho + x] = valor; break; }
          }
        }
      }
      return salida;
    };
    return paso(paso(marca, true), false);
  }

  // Lo que el fondo no alcanza desde la orilla es parte de una pieza (un bordado
  // claro rodeado de cuero, por ejemplo).
  function rellenarHuecos(marca, ancho, alto) {
    var fuera = new Uint8Array(ancho * alto), pila = [], x, y;
    var visitar = function (p) {
      if (!marca[p] && !fuera[p]) { fuera[p] = 1; pila.push(p); }
    };
    for (x = 0; x < ancho; x++) { visitar(x); visitar((alto - 1) * ancho + x); }
    for (y = 0; y < alto; y++) { visitar(y * ancho); visitar(y * ancho + ancho - 1); }
    while (pila.length) {
      var p = pila.pop();
      x = p % ancho;
      if (x > 0) visitar(p - 1);
      if (x < ancho - 1) visitar(p + 1);
      if (p >= ancho) visitar(p - ancho);
      if (p < ancho * (alto - 1)) visitar(p + ancho);
    }
    return fuera.map(function (f) { return f ? 0 : 1; });
  }

  function grupos(marca, ancho, alto) {
    var visto = new Uint8Array(ancho * alto), lista = [];
    for (var inicio = 0; inicio < marca.length; inicio++) {
      if (!marca[inicio] || visto[inicio]) continue;
      var pila = [inicio], g = { x0: ancho, y0: alto, x1: 0, y1: 0, area: 0, puntos: [] };
      visto[inicio] = 1;
      while (pila.length) {
        var p = pila.pop(), x = p % ancho, y = (p - x) / ancho;
        g.area++;
        g.puntos.push(p);
        if (x < g.x0) g.x0 = x;
        if (x + 1 > g.x1) g.x1 = x + 1;
        if (y < g.y0) g.y0 = y;
        if (y + 1 > g.y1) g.y1 = y + 1;
        [x > 0 ? p - 1 : -1, x < ancho - 1 ? p + 1 : -1, p - ancho, p + ancho].forEach(function (v) {
          if (v >= 0 && v < marca.length && marca[v] && !visto[v]) { visto[v] = 1; pila.push(v); }
        });
      }
      lista.push(g);
    }
    return lista;
  }

  function caja(g) { return (g.x1 - g.x0) * (g.y1 - g.y0); }

  // Junta los recuadros que casi están uno dentro del otro (un asa suelta).
  function unir(lista) {
    for (var i = 0; i < lista.length; i++) {
      for (var j = i + 1; j < lista.length; j++) {
        var a = lista[i], b = lista[j];
        var w = Math.min(a.x1, b.x1) - Math.max(a.x0, b.x0);
        var h = Math.min(a.y1, b.y1) - Math.max(a.y0, b.y0);
        if (w > 0 && h > 0 && w * h > 0.5 * Math.min(caja(a), caja(b))) {
          lista[i] = { x0: Math.min(a.x0, b.x0), y0: Math.min(a.y0, b.y0), x1: Math.max(a.x1, b.x1), y1: Math.max(a.y1, b.y1), area: a.area + b.area };
          lista.splice(j, 1);
          return unir(lista);
        }
      }
    }
    return lista;
  }

  // Ordena por renglones, de izquierda a derecha.
  function enOrdenDeLectura(lista) {
    var renglones = [];
    lista.slice().sort(function (a, b) { return (a.y + a.h / 2) - (b.y + b.h / 2); }).forEach(function (r) {
      var ultimo = renglones[renglones.length - 1];
      if (ultimo && r.y + r.h / 2 < ultimo[0].y + ultimo[0].h) ultimo.push(r);
      else renglones.push([r]);
    });
    return [].concat.apply([], renglones.map(function (f) {
      return f.sort(function (a, b) { return a.x - b.x; });
    }));
  }

  // Marca con 1 los píxeles que son pieza y con 0 los que son fondo.
  function mascara(datos, ancho, alto) {
    var marca = marcar(datos, ancho, alto);
    var lado = Math.max(ancho, alto);
    var fino = Math.max(1, Math.round(lado / 400));
    var une = Math.max(2, Math.round(lado / 200));
    // Cerrar (juntar trozos de una pieza) y abrir (quitar trazos delgados).
    marca = extender(extender(marca, ancho, alto, une, 1), ancho, alto, une, 0);
    marca = rellenarHuecos(marca, ancho, alto);
    return extender(extender(marca, ancho, alto, fino, 0), ancho, alto, fino, 1);
  }
  global.mascaraPiezas = mascara;

  // Cuánto se conserva (0 a 255) de cada píxel del recuadro para dejar el fondo
  // en blanco: se descartan las motas sueltas y se suaviza la orilla. Devuelve
  // null si dentro del recuadro no hay pieza.
  global.alfaDeRecuadro = function (marca, ancho, x0, y0, w, h) {
    var corte = new Uint8Array(w * h), x, y;
    for (y = 0; y < h; y++) {
      for (x = 0; x < w; x++) corte[y * w + x] = marca[(y + y0) * ancho + x + x0];
    }
    var trozos = grupos(corte, w, h);
    if (!trozos.length) return null;
    var mayor = trozos.reduce(function (m, g) { return Math.max(m, g.area); }, 0);
    var limpio = new Uint8Array(w * h);
    trozos.forEach(function (g) {
      if (g.area > mayor * 0.05) g.puntos.forEach(function (p) { limpio[p] = 1; });
    });
    var alfa = new Uint8Array(w * h);
    for (y = 0; y < h; y++) {
      for (x = 0; x < w; x++) {
        var suma = 0;
        for (var dy = -1; dy <= 1; dy++) {
          for (var dx = -1; dx <= 1; dx++) {
            var xx = x + dx, yy = y + dy;
            if (xx >= 0 && yy >= 0 && xx < w && yy < h) suma += limpio[yy * w + xx];
          }
        }
        alfa[y * w + x] = Math.round(Math.max(0, suma - 3) / 6 * 255);
      }
    }
    return alfa;
  };

  // Devuelve [{x, y, w, h}] en píxeles de la imagen recibida.
  global.separarPiezas = function (datos, ancho, alto) {
    var marca = mascara(datos, ancho, alto);
    var lado = Math.max(ancho, alto);
    var lista = unir(grupos(marca, ancho, alto).filter(function (g) {
      var w = g.x1 - g.x0, h = g.y1 - g.y0;
      var enOrilla = g.x0 === 0 || g.y0 === 0 || g.x1 === ancho || g.y1 === alto;
      var franja = w > 6 * h || h > 6 * w;
      return g.area > ancho * alto * 0.004 && !(enOrilla && franja);
    }));
    var mayor = lista.reduce(function (m, g) { return Math.max(m, g.area); }, 0);
    var margen = Math.round(lado / 100);
    return enOrdenDeLectura(lista.filter(function (g) { return g.area > mayor * 0.2; }).map(function (g) {
      var x = Math.max(0, g.x0 - margen), y = Math.max(0, g.y0 - margen);
      return { x: x, y: y, w: Math.min(ancho, g.x1 + margen) - x, h: Math.min(alto, g.y1 + margen) - y };
    }));
  };
})(typeof window !== 'undefined' ? window : globalThis);
