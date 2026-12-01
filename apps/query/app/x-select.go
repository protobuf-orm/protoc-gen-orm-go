package app

func (w *fileWork) xRcvWithSelect() {
	name_x := w.entity.Name()
	x_get := "*" + name_x + "GetRequest"
	m_get := w.msg("GetRequest")

	w.P("func (x ", x_get, ") WithSelect(f func(s *", name_x+"Select", ")) ", x_get, " {")
	w.P("	if !x.", w.accessor(m_get, "select", "Has"), "() {")
	w.P("		x.", w.set(m_get, "select"), "(&", name_x+"Select", "{})")
	w.P("	}")
	w.P("	f(x.", w.get(m_get, "select"), "())")
	w.P("	return x")
	w.P("}")
	w.P("")
}
