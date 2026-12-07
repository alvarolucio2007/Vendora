package ports
type Hasher interface{
	Hash(password string)(string,error)
	Check(password string,hash string)(bool,error)
}
