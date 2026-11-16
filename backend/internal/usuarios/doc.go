// Package usuarios es el módulo de cuentas y sesiones (ver docs/ARQUITECTURA.md §2 y §4):
// registro, ingreso, salida y validación de sesiones. Las reglas puras (nick,
// contraseña, vida de la sesión) están en dominio.go; los casos de uso en
// servicio.go; la base en postgres/ y la API en http/.
package usuarios
