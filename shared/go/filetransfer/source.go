// Package filetransfer implements the grant-scoped NATS source chunk protocol.
package filetransfer

import (
	"context"
	"errors"

	filescontract "lite-nas/shared/contracts/files"
	"lite-nas/shared/fileaccess"
	"lite-nas/shared/messaging"
)

// ChunkLength returns the bounded raw byte count for an authorized source read.
// A caller must authorize and stat the file before using this result.
func ChunkLength(size, offset int64) (int64, error) {
	if size <= 0 || offset < 0 || offset > filescontract.SourceMaxOffset || offset >= size {
		return 0, errors.New("invalid source chunk offset")
	}
	length := size - offset
	if length > filescontract.SourceChunkBytes {
		length = filescontract.SourceChunkBytes
	}
	return length, nil
}

// ReadPrefix authorizes a source through File Service and consumes up to limit
// bytes in bounded NATS replies. A zero limit obtains identity without bytes.
// The returned bytes are owned by the caller and are never retained here.
func ReadPrefix(ctx context.Context, client messaging.Client, path, grant string, limit int64) (filescontract.SourceReadResponse, []byte, error) {
	if client == nil || fileaccess.ValidateHostPath(path) != nil || len(grant) != 43 || limit < 0 || limit > filescontract.SourceMaxOffset+1 {
		return filescontract.SourceReadResponse{}, nil, errors.New("invalid source read")
	}
	request := filescontract.SourceReadRequest{Path: path, Grant: grant, MetadataOnly: true}
	var stat filescontract.SourceReadResponse
	if err := client.Request(ctx, filescontract.SourceReadRPCSubject, request, &stat); err != nil {
		return filescontract.SourceReadResponse{}, nil, err
	}
	if stat.Size < 0 || stat.Identity == "" || len(stat.Identity) > 128 || stat.ContentType == "" || len(stat.ContentType) > 256 || len(stat.Data) != 0 {
		return filescontract.SourceReadResponse{}, nil, errors.New("invalid source identity")
	}
	if limit > stat.Size {
		limit = stat.Size
	}
	data := make([]byte, 0, limit)
	for int64(len(data)) < limit {
		request.MetadataOnly = false
		request.Offset = int64(len(data))
		var chunk filescontract.SourceReadResponse
		if err := client.Request(ctx, filescontract.SourceReadRPCSubject, request, &chunk); err != nil {
			return filescontract.SourceReadResponse{}, nil, err
		}
		length, err := ChunkLength(stat.Size, request.Offset)
		if err != nil || chunk.Size != stat.Size || chunk.Identity != stat.Identity || chunk.ContentType != stat.ContentType || int64(len(chunk.Data)) != length {
			return filescontract.SourceReadResponse{}, nil, errors.New("source changed during read")
		}
		remaining := limit - int64(len(data))
		if int64(len(chunk.Data)) > remaining {
			data = append(data, chunk.Data[:remaining]...)
		} else {
			data = append(data, chunk.Data...)
		}
	}
	return stat, data, nil
}
