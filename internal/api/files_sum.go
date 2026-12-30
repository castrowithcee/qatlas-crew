package api

// MethodFilesSum computes checksums on the machine of the files, so that two folders can be compared without their
// contents. A server has it with proto.CapFileSums. Like files.transfer it is asked on a connection of its own, and
// nothing here uses the rights of root.
const MethodFilesSum = "files.sum" // FilesSum, FileSums

// MethodFilesReadable says which files can be read, without reading them. A server has it with
// proto.CapFilesReadable. Its answer holds a Reason for a file that cannot be read and never a Sum.
const MethodFilesReadable = "files.readable" // FilesSum, FileSums

// FilesSum asks for the checksums of the files Paths below the root. FilesAt.Path is not used.
type FilesSum struct {
	FilesAt
	Paths []string `json:"paths"`
}

// FileSums holds them in the order asked for.
type FileSums struct {
	Root string    `json:"root"`
	Sums []FileSum `json:"sums"`
}

// FileSum is the checksum of one file, or why there is none.
type FileSum struct {
	Sum    string `json:"sum,omitempty"`
	Reason string `json:"reason,omitempty"`
}
