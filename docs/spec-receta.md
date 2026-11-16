# Spec — Receta

Estructura y reglas de una receta en el backend. Sin tecnología.

---

## 1. Estructura

```
Receta
├─ id                identificador único y estable
├─ usuario_id        id del usuario que la creó (su dueño)
├─ visibilidad       privada | pública            (nueva: privada)
├─ basadaEn?         id de la receta original y usuario_id de su autor, si es una copia
├─ nombre            texto, obligatorio
├─ porcionesBase     número entero ≥ 1
├─ ingredientes[]
│   ├─ id
│   ├─ orden         posición en la lista
│   ├─ nombre        texto, obligatorio
│   ├─ cantidad?     número > 0, o vacío ("c/n", "a gusto")
│   ├─ unidad?       texto (g, ml, cucharada, unidad…)
│   └─ nota?         texto; puede tener referencias a otras recetas
├─ pasos[]
│   ├─ id
│   ├─ orden
│   └─ texto         puede tener referencias a otras recetas
├─ fotos[]           máximo 10
│   ├─ id
│   ├─ orden         la primera es la portada
│   ├─ archivo       referencia propia (nunca una ruta del dispositivo)
│   └─ descripción?  texto
├─ observaciones[]   notas que no son pasos ("va muy bien con salsa de ajo")
│   ├─ id
│   └─ texto         puede tener referencias a otras recetas
├─ tags[]            palabras que describen la receta: #salsa, #tomate (§3)
├─ referencias[]     DERIVADO: ids de las recetas que usa (no se carga a mano)
├─ creadaEn
├─ actualizadaEn
└─ versión           para detectar ediciones simultáneas
```

## 2. Referencias a otras recetas

Sirven para que una receta use otra: la salsa crema usa la **bechamel**,
varios ramen usan el mismo **caldo base**.

- Se escriben dentro del texto de un **paso**, la **nota de un ingrediente**
  o una **observación**, con el formato:

  ```
  [[idReceta|Texto visible]]
  ```

  Ejemplo de paso: `Preparar una [[a1b2c3|bechamel]] y agregarle la crema.`

- En la app se ve "bechamel" como texto tocable que abre esa receta.
- La lista `referencias` se **calcula sola** leyendo esos textos cada vez que
  se guarda la receta.
- La receta referenciada muestra la sección **"Usada en"** (qué recetas la
  usan), y la que referencia muestra **"Esta receta usa"**.

## 3. Tags (#)

Palabras que describen la receta y sirven para encontrarla:
`#salsa` `#tomate` `#pastas` `#cocina-paraguaya` `#vegetariano`.

- **Cargar**: en el campo de tags de la receta se escribe con o sin `#`
  (`salsa` o `#salsa` dan lo mismo). Mientras escribís, se sugieren los tags
  que ya usaste.
- **Guardar**: sin el `#`, en minúsculas y sin espacios sobrantes. Los
  espacios del medio se convierten en guion: "Cocina Paraguaya" →
  `cocina-paraguaya`.
- **Mostrar**: siempre con `#` delante (`#cocina-paraguaya`).
- **Tocar un tag**: abre la búsqueda con todas las recetas que lo tienen
  (las tuyas y, en el buscador de públicas, las públicas).
- **Límites**: hasta 20 tags por receta y hasta 30 caracteres cada uno.
- **Sin repetir**: el mismo tag no puede estar dos veces en una receta
  (`#Salsa` y `#salsa` son el mismo).
- Las tildes se guardan como se escribieron (`#limón`), pero la búsqueda
  las ignora: `#limon` encuentra `#limón`.

## 4. Reglas

| # | Regla |
|---|---|
| R1 | `nombre` no vacío y `porcionesBase ≥ 1`. |
| R2 | `cantidad` es un número mayor que 0 o está vacía. Nunca texto. ("½" se guarda como 0.5.) |
| R3 | Ingredientes y pasos mantienen un orden explícito y estable. |
| R4 | Las referencias se derivan del texto (§2). Se puede referenciar una receta propia o una pública de otra persona. |
| R5 | Una receta no se puede referenciar a sí misma. |
| R6 | Se permiten ciclos (A usa B y B usa A), con un aviso al guardar. |
| R7 | Borrar una receta que otras usan: se muestra cuáles la usan y se pide confirmación. Esas referencias quedan como "receta no disponible". |
| R8 | Una referencia a una receta que la persona no puede ver (privada de otro, o borrada) se muestra como "receta no disponible". |
| R9 | Hasta 10 fotos; se guardan redimensionadas (miniatura y tamaño de pantalla). Tienen la misma visibilidad que la receta. |
| R10 | Los tags siguen las reglas de §3: normalizados, sin repetir, máximo 20. |
| R11 | La búsqueda encuentra por nombre, tag o ingrediente, sin distinguir mayúsculas ni tildes. |
| R12 | Solo el usuario de `usuario_id` edita, borra o cambia la visibilidad. Toda receta nueva es privada. |
| R13 | Si dos dispositivos editan a la vez, el segundo recibe un conflicto (gracias a `versión`) en lugar de pisar los cambios. |
| R14 | `usuario_id` lo pone el backend a partir de la sesión de quien crea la receta; la app nunca lo envía ni lo puede cambiar. |
| R15 | Si el usuario borra su cuenta y elige dejar sus recetas públicas como anónimas, el `usuario_id` de esas recetas pasa al "autor anónimo". |

## 5. Escalado de porciones

Ver la receta para otra cantidad de personas, **sin modificar** la guardada.

```
cantidadMostrada = cantidad × (porcionesElegidas / porcionesBase)
```

- Los ingredientes sin cantidad ("c/n", "a gusto") no cambian.
- Los números dentro del texto de los pasos **no** se escalan.
- Mínimo 1 porción.
- El backend ofrece "dame la receta para N porciones"; las apps aplican la
  misma regla en pantalla para que el selector − / + sea instantáneo.

## 6. Ejemplo

```json
{
  "id": "f3a9…",
  "usuario_id": "usr-123",
  "visibilidad": "privada",
  "basadaEn": null,
  "nombre": "Salsa crema",
  "porcionesBase": 4,
  "ingredientes": [
    { "id": "i1", "orden": 1, "nombre": "Bechamel", "cantidad": 500, "unidad": "ml",
      "nota": "Ver [[a1b2c3|bechamel]]" },
    { "id": "i2", "orden": 2, "nombre": "Crema de leche", "cantidad": 200, "unidad": "ml", "nota": null },
    { "id": "i3", "orden": 3, "nombre": "Sal y pimienta", "cantidad": null, "unidad": null, "nota": "a gusto" }
  ],
  "pasos": [
    { "id": "p1", "orden": 1, "texto": "Calentar la [[a1b2c3|bechamel]] a fuego bajo." },
    { "id": "p2", "orden": 2, "texto": "Agregar la crema y mezclar 2 minutos." }
  ],
  "fotos": [
    { "id": "f1", "orden": 0, "archivo": "media/9d8e…", "descripción": "Salsa terminada" }
  ],
  "observaciones": [
    { "id": "o1", "texto": "Va muy bien con pastas rellenas." }
  ],
  "tags": ["salsa", "crema", "pastas"],
  "referencias": ["a1b2c3"],
  "creadaEn": "2026-11-16T10:00:00Z",
  "actualizadaEn": "2026-11-16T10:00:00Z",
  "versión": 1
}
```

Los tags se muestran como `#salsa` `#crema` `#pastas`.

Al escalarla a 2 porciones: bechamel 250 ml, crema 100 ml; "sal y pimienta"
queda igual.