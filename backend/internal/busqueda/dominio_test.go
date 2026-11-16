package busqueda

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestNuevaConsulta_Texto(t *testing.T) {
	c, err := NuevaConsulta("  Salsa de TOMATE  ")
	if err != nil {
		t.Fatal(err)
	}
	if c.EsTag() || !slices.Equal(c.Palabras, []string{"salsa", "de", "tomate"}) || c.Texto != "salsa de tomate" {
		t.Fatalf("consulta = %+v", c)
	}
	// Todas las palabras; la última es prefijo. Con peso a (nombre) o b (tags) para doc_busqueda.
	if c.TSQuery() != "salsa & de & tomate:*" || c.TSNombre() != "salsa:a & de:a & tomate:*a" || c.TSTags() != "salsa:b & de:b & tomate:*b" {
		t.Fatalf("tsquery: %q / %q / %q", c.TSQuery(), c.TSNombre(), c.TSTags())
	}
	if d := c.ConPalabras([]string{"salsa", "tomate"}); d.Texto != "salsa tomate" || d.TSQuery() != "salsa & tomate:*" {
		t.Fatalf("ConPalabras = %+v", d)
	}
}

func TestNuevaConsulta_Tildes(t *testing.T) {
	// Las tildes se quitan en SQL con normalizar() (la misma que las columnas
	// *_busqueda); acá solo se pasa a minúsculas y se separan las palabras.
	c, err := NuevaConsulta("LIMÓN")
	if err != nil || !slices.Equal(c.Palabras, []string{"limón"}) {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestNuevaConsulta_Tag(t *testing.T) {
	for entrada, tag := range map[string]string{
		"#limon": "limon", "#Limón": "limón", "  #Cocina Paraguaya ": "cocina-paraguaya", "##salsa": "salsa",
	} {
		c, err := NuevaConsulta(entrada)
		if err != nil || !c.EsTag() || c.Tag != tag {
			t.Errorf("NuevaConsulta(%q) = %+v, %v; se esperaba tag %q", entrada, c, err, tag)
		}
	}
	if _, err := NuevaConsulta("#!!"); !errors.Is(err, ErrBusquedaInvalida) {
		t.Fatalf("# sin tag: %v", err)
	}
}

func TestNuevaConsulta_CaracteresQueNoRompenElTsquery(t *testing.T) {
	// to_tsquery interpreta & | ! : ( ) ' *: solo pasan letras y dígitos.
	c, err := NuevaConsulta(`pollo & (papas | !batata):* 'al' "horno"`)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(c.Palabras, []string{"pollo", "papas", "batata", "al", "horno"}) {
		t.Fatalf("palabras = %q", c.Palabras)
	}
	if ts := c.TSQuery(); strings.ContainsAny(strings.NewReplacer(" & ", "", ":*", "").Replace(ts), "&|!():'*\"") {
		t.Fatalf("quedaron operadores del usuario: %q", ts)
	}
	// El texto para LIKE conserva solo las palabras (sin % ni _ del usuario: no son letras).
	if c.Texto != "pollo papas batata al horno" {
		t.Fatalf("texto = %q", c.Texto)
	}
	c, _ = NuevaConsulta("100%_ganas")
	if c.Texto != "100 ganas" {
		t.Fatalf("comodines de LIKE: %q", c.Texto)
	}
}

func TestNuevaConsulta_MaximoOchoPalabras(t *testing.T) {
	c, err := NuevaConsulta("uno dos tres cuatro cinco seis siete ocho nueve diez once doce")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Palabras) != PalabrasMax || c.Palabras[7] != "ocho" || strings.Contains(c.Texto, "nueve") {
		t.Fatalf("palabras = %q, texto = %q", c.Palabras, c.Texto)
	}
	if strings.Count(c.TSQuery(), "&") != PalabrasMax-1 {
		t.Fatalf("tsquery = %q", c.TSQuery())
	}
}

func TestNuevaConsulta_Invalidas(t *testing.T) {
	for _, q := range []string{"", "   ", "a", strings.Repeat("x", QLargoMax+1), "¡!¿?"} {
		if _, err := NuevaConsulta(q); !errors.Is(err, ErrBusquedaInvalida) {
			t.Errorf("NuevaConsulta(%q): %v", q, err)
		}
	}
	// Dos caracteres alcanzan; una sola palabra de 1 letra también, si el total llega a 2.
	if _, err := NuevaConsulta("ñu"); err != nil {
		t.Errorf("ñu: %v", err)
	}
}

func TestPagina(t *testing.T) {
	for _, p := range []int{1, 5, PaginasMax} {
		if desde, err := Desde(p); err != nil || desde != (p-1)*PorPagina {
			t.Errorf("Desde(%d) = %d, %v", p, desde, err)
		}
	}
	for _, p := range []int{0, -1, PaginasMax + 1} {
		if _, err := Desde(p); !errors.Is(err, ErrPaginaInvalida) {
			t.Errorf("Desde(%d): %v", p, err)
		}
	}
}

func TestNuevaConsultaUsuarios(t *testing.T) {
	q, err := NuevaConsultaUsuarios("  @Maria_G ")
	if err != nil || q != "maria_g" {
		t.Fatalf("%q %v", q, err)
	}
	for _, mal := range []string{"", "@", "m", strings.Repeat("a", NickBusquedaMax+1)} {
		if _, err := NuevaConsultaUsuarios(mal); !errors.Is(err, ErrBusquedaInvalida) {
			t.Errorf("%q: %v", mal, err)
		}
	}
	// Lo que no puede ser parte de un nick se descarta (también % y _ de LIKE: _ sí es válido en un nick).
	if q, _ := NuevaConsultaUsuarios("ma%ría"); q != "mara" {
		t.Errorf("ma%%ría → %q", q)
	}
}
