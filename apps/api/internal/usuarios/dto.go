package usuarios

// UsuarioDTO representa la identidad configurada para un consumidor del servicio.
type UsuarioDTO struct {
	ID       string
	Permisos []string
}
