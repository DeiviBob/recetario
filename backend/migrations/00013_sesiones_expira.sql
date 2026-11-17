-- +goose Up
-- Barrido global de sesiones vencidas (Fase 9, ARQUITECTURA §4): cada hora borra en
-- lotes de 1000 las de expira_en <= now(). El tope absoluto de 365 días no necesita
-- condición propia: el CHECK de la 00002 garantiza expira_en <= creada_en + 365 días.
CREATE INDEX sesiones_expira_en ON sesiones (expira_en);

-- +goose Down
DROP INDEX sesiones_expira_en;
