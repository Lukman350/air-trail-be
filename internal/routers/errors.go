package routers

type Cat021Error struct {
	Message string
}

func (err *Cat021Error) Error() string {
	return err.Message
}
