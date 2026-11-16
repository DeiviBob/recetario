package http

import (
	"context"
	"mime"
	"net"
	"net/http"
	"strings"
)

// Códigos de error de los middlewares de esta sección.
const (
	CodigoOrigenNoPermitido = "origen_no_permitido"
	CodigoTipoNoSoportado   = "tipo_contenido_no_soportado"
	tipoJSON                = "application/json"
	tipoMultipart           = "multipart/form-data"
	ipDesconocida           = "desconocida"
	encabezadoOrigin        = "Origin"
	encabezadoContentType   = "Content-Type"
)

// ProtegerEscrituras es la defensa CSRF de ARQUITECTURA §4 (junto con la cookie
// SameSite=Lax). En POST, PUT, PATCH y DELETE:
//   - si viene Origin y no está en la lista → 403 origen_no_permitido. Sin Origin
//     se deja pasar: los navegadores siempre lo mandan en estos métodos, así que
//     no hay CSRF posible, y los clientes que no son navegador no lo mandan;
//   - si hay cuerpo, tiene que ser application/json (o multipart en las rutas
//     de prefijosMultipart) → si no, 415 tipo_contenido_no_soportado.
func ProtegerEscrituras(origenes []string, prefijosMultipart ...string) func(http.Handler) http.Handler {
	permitidos := make(map[string]bool, len(origenes))
	for _, o := range origenes {
		permitidos[strings.ToLower(o)] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !escribe(r.Method) {
				next.ServeHTTP(w, r)
				return
			}
			if o := r.Header.Get(encabezadoOrigin); o != "" && !permitidos[strings.ToLower(o)] {
				Escribir(w, NuevoProblema(http.StatusForbidden, CodigoOrigenNoPermitido, "Origen no permitido"))
				return
			}
			if tieneCuerpo(r) && !tipoAceptado(r, prefijosMultipart) {
				Escribir(w, NuevoProblema(http.StatusUnsupportedMediaType, CodigoTipoNoSoportado,
					"El cuerpo tiene que ser JSON"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func escribe(metodo string) bool {
	switch metodo {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

func tieneCuerpo(r *http.Request) bool {
	// net/http pasa Transfer-Encoding a r.TransferEncoding y lo quita de los headers.
	return r.ContentLength > 0 || len(r.TransferEncoding) > 0 || r.Header.Get(encabezadoContentType) != ""
}

func tipoAceptado(r *http.Request, prefijosMultipart []string) bool {
	tipo, _, err := mime.ParseMediaType(r.Header.Get(encabezadoContentType))
	if err != nil {
		return false
	}
	if tipo == tipoJSON {
		return true
	}
	if tipo == tipoMultipart {
		for _, p := range prefijosMultipart {
			if strings.HasPrefix(r.URL.Path, p) {
				return true
			}
		}
	}
	return false
}

type claveIP struct{}

// IP guarda en el contexto la IP del cliente (para el rate limit). Por ahora
// es RemoteAddr: confiar en X-Forwarded-For queda para cuando haya un proxy
// conocido delante (ARQUITECTURA §14).
func IP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || ip == "" {
			ip = ipDesconocida
		}
		next.ServeHTTP(w, r.WithContext(ConIP(r.Context(), ip)))
	})
}

// ConIP pone la IP del cliente en el contexto.
func ConIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, claveIP{}, ip)
}

// IPCliente devuelve la IP que puso el middleware IP.
func IPCliente(ctx context.Context) string {
	if ip, ok := ctx.Value(claveIP{}).(string); ok {
		return ip
	}
	return ipDesconocida
}
