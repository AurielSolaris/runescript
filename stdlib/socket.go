package stdlib

type socketDescriptor struct {
	fd     int
	closed bool
}

type socketInterest struct {
	descriptor *socketDescriptor
	events     int16
}

type socketReadResult struct {
	data       []byte
	wouldBlock bool
}

type socketPeer struct {
	pid int32
	uid uint32
	gid uint32
}
