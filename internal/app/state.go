package app

// State manages application-wide state
type State struct {
	CurrentView string
	Data        map[string]interface{}
	IsLoading   bool
}

func NewState() *State {
	return &State{
		CurrentView: "home",
		Data:        make(map[string]interface{}),
		IsLoading:   false,
	}
}

func (s *State) SetView(view string) {
	s.CurrentView = view
}

func (s *State) SetData(key string, value interface{}) {
	s.Data[key] = value
}

func (s *State) GetData(key string) interface{} {
	return s.Data[key]
}
