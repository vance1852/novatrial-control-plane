package database

func panicOutcome(value any) any {
	if value == nil {
		return nil
	}
	return value
}

func rollbackAfterPanic(value any) bool {
	return value != nil
}
