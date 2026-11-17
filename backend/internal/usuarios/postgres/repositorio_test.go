package postgres

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"recetario/internal/plataforma/db/testdb"
)

// TestPlanes_BarridoDeSesiones verifica que el barrido global de sesiones vencidas
// (Fase 9) recorre el índice sesiones_expira_en: con 2000 usuarios × 25 sesiones
// vigentes y 500 vencidas, ningún Seq Scan de la tabla. Corre en una transacción que se
// deshace. EXPLAIN ANALYZE en el log (-v).
func TestPlanes_BarridoDeSesiones(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := t.Context()
	prefijo := "ses" + strconv.FormatInt(time.Now().UnixNano()%1e9, 36) + "_"
	if _, err := pool.Exec(ctx, `
		WITH u AS (
		  INSERT INTO usuarios (id, nick, creado_en)
		  SELECT gen_random_uuid(), $1 || substr(md5(random()::text), 1, 12), now() FROM generate_series(1, 2000)
		  RETURNING id
		)
		INSERT INTO sesiones (token_hash, usuario_id, creada_en, expira_en, ultimo_uso_en)
		SELECT sha256((u.id::text || g)::bytea), u.id, now() - interval '1 day',
		       CASE WHEN g = 1 AND random() < 0.25 THEN now() - interval '1 hour' ELSE now() + g * interval '1 day' END,
		       now() - interval '1 day'
		FROM u, generate_series(1, 25) AS g`, prefijo); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "ANALYZE sesiones"); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	filas, err := tx.Query(ctx, "EXPLAIN (ANALYZE, BUFFERS) "+barrerSesionesVencidas, time.Now(), 1000)
	if err != nil {
		t.Fatal(err)
	}
	var plan []string
	for filas.Next() {
		var linea string
		if err := filas.Scan(&linea); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, linea)
	}
	filas.Close()
	texto := strings.Join(plan, "\n")
	t.Logf("EXPLAIN ANALYZE barrido de sesiones:\n%s", texto)
	if !strings.Contains(texto, "Index Scan using sesiones_expira_en") ||
		(!strings.Contains(texto, "Index Scan on sesiones_pkey") && !strings.Contains(texto, "Index Scan using sesiones_pkey")) {
		t.Errorf("el barrido debe elegir el lote por sesiones_expira_en y borrarlo por la PK")
	}
	if strings.Contains(texto, "Seq Scan") {
		t.Errorf("el barrido no debe recorrer la tabla entera")
	}
}
