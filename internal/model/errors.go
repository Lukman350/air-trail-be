package model

// NotFoundError means the data does not exist, upstream or here; handlers answer 404.
type NotFoundError struct {
	Message string
}

func (err *NotFoundError) Error() string {
	return err.Message
}
