package security

import("crypto/aes";"crypto/cipher";"crypto/rand";"encoding/base64";"errors";"io";"os")
type Cipher struct{aead cipher.AEAD}
func NewFromEnv()(Cipher,error){raw:=os.Getenv("HART_DATA_ENCRYPTION_KEY");if raw==""{return Cipher{},errors.New("HART_DATA_ENCRYPTION_KEY is not configured")};key,e:=base64.StdEncoding.DecodeString(raw);if e!=nil{return Cipher{},errors.New("HART_DATA_ENCRYPTION_KEY must be base64")};if len(key)!=32{return Cipher{},errors.New("HART_DATA_ENCRYPTION_KEY must decode to exactly 32 bytes")};block,e:=aes.NewCipher(key);if e!=nil{return Cipher{},e};aead,e:=cipher.NewGCM(block);if e!=nil{return Cipher{},e};return Cipher{aead:aead},nil}
func(c Cipher)Encrypt(plain []byte)([]byte,[]byte,error){nonce:=make([]byte,c.aead.NonceSize());if _,e:=io.ReadFull(rand.Reader,nonce);e!=nil{return nil,nil,e};return c.aead.Seal(nil,nonce,plain,nil),nonce,nil}
func(c Cipher)Decrypt(ciphertext,nonce []byte)([]byte,error){if len(nonce)!=c.aead.NonceSize(){return nil,errors.New("invalid nonce")};return c.aead.Open(nil,nonce,ciphertext,nil)}
