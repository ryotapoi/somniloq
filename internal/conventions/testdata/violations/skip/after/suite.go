package pkg

type unrelated struct{}

func (unrelated) Skip(string) {}

type suite struct{}

func (suite) T() unrelated { return unrelated{} }
