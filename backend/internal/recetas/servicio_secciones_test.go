package recetas_test

import (
	"strings"
	"testing"

	"recetario/internal/recetas"
)

// tartaConSecciones tiene 3 secciones de ingredientes, 2 de pasos y un rango.
func tartaConSecciones() recetas.Contenido {
	masa, relleno, pintar := ptr("Para la masa"), ptr("Para el relleno"), ptr("Para pintar")
	return recetas.Contenido{
		Nombre:        "Tarta de verduras",
		PorcionesBase: 4,
		Ingredientes: []recetas.Ingrediente{
			{Nombre: "Harina", Cantidad: ptr(250.0), Unidad: ptr("g"), Seccion: masa},
			{Nombre: "Manteca", Cantidad: ptr(100.0), Unidad: ptr("g"), Seccion: masa},
			{Nombre: "Acelga", Cantidad: ptr(1.0), Unidad: ptr("atado"), Seccion: relleno},
			{Nombre: "Huevos", Cantidad: ptr(3.0), Seccion: relleno},
			{Nombre: "Leche", Cantidad: ptr(60.0), CantidadMax: ptr(70.0), Unidad: ptr("ml"), Seccion: pintar},
		},
		Pasos: []recetas.Paso{
			{Texto: "Mezclar la harina con la manteca.", Seccion: ptr("La masa")},
			{Texto: "Dejar reposar 30 minutos.", Seccion: ptr("La masa")},
			{Texto: "Saltear la acelga.", Seccion: ptr("Armado")},
			{Texto: "Armar y hornear.", Seccion: ptr("Armado")},
		},
		Tags: []string{"tarta"},
	}
}

func seccionDe(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

func TestSecciones_CreaLeeYEscalaElRango(t *testing.T) {
	e := nuevoEntorno(t)
	yo := e.usuario(t)
	ctx := t.Context()

	creada := e.crearContenido(t, yo, tartaConSecciones())
	leida, err := e.svc.Obtener(ctx, yo, true, creada.ID, ptr(8))
	if err != nil {
		t.Fatal(err)
	}
	esperadas := []string{"Para la masa", "Para la masa", "Para el relleno", "Para el relleno", "Para pintar"}
	for i, ing := range leida.Escalados {
		if seccionDe(ing.Seccion) != esperadas[i] {
			t.Errorf("ingrediente %d: sección %q, se esperaba %q", i, seccionDe(ing.Seccion), esperadas[i])
		}
	}
	for i, p := range leida.Pasos {
		if want := []string{"La masa", "La masa", "Armado", "Armado"}[i]; seccionDe(p.Seccion) != want {
			t.Errorf("paso %d: sección %q, se esperaba %q", i, seccionDe(p.Seccion), want)
		}
	}
	leche := leida.Escalados[4]
	if *leche.Cantidad != 60 || *leche.CantidadMax != 70 {
		t.Fatalf("guardadas: %v %v", *leche.Cantidad, *leche.CantidadMax)
	}
	if *leche.CantidadEscalada != 120 || leche.CantidadMaxEscalada == nil || *leche.CantidadMaxEscalada != 140 {
		t.Fatalf("escaladas: %v %v", *leche.CantidadEscalada, leche.CantidadMaxEscalada)
	}
	if *leche.CantidadMostrada != "120–140 ml" {
		t.Fatalf("mostrada: %q", *leche.CantidadMostrada)
	}
	if leida.Escalados[0].CantidadMaxEscalada != nil {
		t.Fatalf("sin rango no hay máximo escalado: %v", *leida.Escalados[0].CantidadMaxEscalada)
	}

	// Editar: sin secciones y sin rango.
	c := tartaConSecciones()
	for i := range c.Ingredientes {
		c.Ingredientes[i].ID = leida.Ingredientes[i].ID
		c.Ingredientes[i].Seccion = nil
	}
	c.Ingredientes[4].CantidadMax = nil
	c.Pasos[2].Seccion = ptr("  ")
	editada, err := e.svc.Actualizar(ctx, yo, true, creada.ID, creada.Version, c)
	if err != nil {
		t.Fatal(err)
	}
	if editada.Ingredientes[0].Seccion != nil || editada.Ingredientes[4].CantidadMax != nil ||
		editada.Pasos[2].Seccion != nil || seccionDe(editada.Pasos[3].Seccion) != "Armado" {
		t.Fatalf("editada: %+v %+v", editada.Ingredientes, editada.Pasos)
	}

	// Sin secciones ni rango, el JSONB queda como antes de la Fase 10.
	var ingredientes, pasos string
	if err := e.pool.QueryRow(ctx, "SELECT ingredientes::text, pasos::text FROM recetas WHERE id = $1", creada.ID).
		Scan(&ingredientes, &pasos); err != nil {
		t.Fatal(err)
	}
	for _, clave := range []string{`"seccion": "Para`, `"cantidadMax"`} {
		if strings.Contains(ingredientes, clave) {
			t.Errorf("ingredientes guarda %s: %s", clave, ingredientes)
		}
	}
	if !strings.Contains(pasos, `"seccion": "La masa"`) || strings.Contains(pasos, `"seccion": null`) {
		t.Errorf("pasos: %s", pasos)
	}
}

func TestSecciones_RecetaViejaSinClaves(t *testing.T) {
	e := nuevoEntorno(t)
	yo := e.usuario(t)
	ctx := t.Context()
	r := e.crearContenido(t, yo, ejemploSpec())
	// Como la guardaba la Fase 9: sin seccion ni cantidadMax.
	if _, err := e.pool.Exec(ctx, `UPDATE recetas SET
		ingredientes = jsonb_build_array(jsonb_build_object('id', $2::text, 'orden', 0, 'nombre', 'Leche', 'cantidad', 500, 'unidad', 'ml', 'nota', null)),
		pasos = jsonb_build_array(jsonb_build_object('id', $3::text, 'orden', 0, 'texto', 'Calentar.'))
		WHERE id = $1`, r.ID, r.Ingredientes[0].ID, r.Pasos[0].ID); err != nil {
		t.Fatal(err)
	}
	leida, err := e.svc.Obtener(ctx, yo, true, r.ID, ptr(2))
	if err != nil {
		t.Fatal(err)
	}
	ing := leida.Escalados[0]
	if ing.Seccion != nil || ing.CantidadMax != nil || ing.CantidadMaxEscalada != nil || *ing.CantidadMostrada != "250 ml" {
		t.Fatalf("ingrediente viejo: %+v", ing)
	}
	if leida.Pasos[0].Seccion != nil {
		t.Fatalf("paso viejo: %+v", leida.Pasos[0])
	}
}

func TestSecciones_Validacion(t *testing.T) {
	e := nuevoEntorno(t)
	yo := e.usuario(t)
	c := tartaConSecciones()
	c.Ingredientes[0].CantidadMax = ptr(100.0) // ≤ 250
	c.Ingredientes[2].Cantidad = nil           // máximo sin cantidad
	c.Ingredientes[2].CantidadMax = ptr(2.0)
	for i := range 21 {
		c.Pasos = append(c.Pasos, recetas.Paso{Texto: "p", Seccion: ptr(string(rune('A' + i)))})
	}
	_, err := e.svc.Crear(t.Context(), yo, true, c)
	got := codigosValidacion(t, err)
	if got["ingredientes[0].cantidadMax"] != "rango_invalido" || got["ingredientes[2].cantidadMax"] != "rango_invalido" ||
		got["pasos"] != "demasiadas_secciones" || len(got) != 3 {
		t.Fatalf("campos = %v", got)
	}
}

func TestCopiar_ConservaSeccionesYRango(t *testing.T) {
	e := nuevoEntorno(t)
	autora, yo := e.usuario(t), e.usuario(t)
	original := e.publicar(t, autora, e.crearContenido(t, autora, tartaConSecciones()))
	copia := e.copiar(t, yo, original.ID)
	for i, ing := range copia.Ingredientes {
		if seccionDe(ing.Seccion) != seccionDe(original.Ingredientes[i].Seccion) {
			t.Errorf("ingrediente %d: %q", i, seccionDe(ing.Seccion))
		}
	}
	for i, p := range copia.Pasos {
		if seccionDe(p.Seccion) != seccionDe(original.Pasos[i].Seccion) {
			t.Errorf("paso %d: %q", i, seccionDe(p.Seccion))
		}
	}
	if m := copia.Ingredientes[4].CantidadMax; m == nil || *m != 70 {
		t.Fatalf("rango de la copia: %v", m)
	}
}
