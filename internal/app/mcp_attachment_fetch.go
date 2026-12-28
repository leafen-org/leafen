package app

import (
	"context"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var errMCPAttachmentInvalid = errors.New("LEAFEN_MCP_ATTACHMENT_INVALID")

// mcpAttachmentURLRefused is a source_url refused for the reason given,
// said to the agent as that (mcpFileToolError): an address that isn't
// public, one that couldn't be reached, an answer that isn't the file —
// each its own fix, none of them the workspace's type or size rules.
func mcpAttachmentURLRefused(format string, args ...any) error {
	return refuse(errMCPAttachmentInvalid, format, args...)
}

func fetchMCPAttachmentURL(
	ctx context.Context,
	rawURL, filename, expectedContentType string,
) ([]byte, string, error) {
	normalized, err := normalizeOutboundPublicURL(rawURL, 8192, true)
	if errors.Is(err, errOutboundUnsafeDestination) {
		return nil, "", mcpAttachmentURLRefused("source_url isn't a public address: %s", refusalReason(err))
	}
	if err != nil {
		return nil, "", mcpAttachmentURLRefused("source_url can't be fetched: %s", refusalReason(err))
	}
	parsed, err := url.Parse(normalized)
	if err != nil || parsed.Scheme != "https" {
		return nil, "", mcpAttachmentURLRefused("source_url starts with https://; a file is fetched over HTTPS only")
	}
	requestContext, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	request, err := http.NewRequestWithContext(requestContext, http.MethodGet, normalized, nil)
	if err != nil {
		return nil, "", mcpAttachmentURLRefused("source_url isn't a web address the server can ask")
	}
	request.Header.Set("Accept", "*/*")
	request.Header.Set("User-Agent", "LeafenMCP/2")
	client := newMCPAttachmentHTTPClient()
	defer client.CloseIdleConnections()
	response, err := client.Do(request)
	if err != nil {
		return nil, "", mcpAttachmentUnreachable(err)
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode >= http.StatusMultipleChoices && response.StatusCode < http.StatusBadRequest &&
		response.Header.Get("Location") != "":
		return nil, "", mcpAttachmentURLRefused("source_url answered HTTP %d, sending to another address; give the address the file is at", response.StatusCode)
	case response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices:
		return nil, "", mcpAttachmentURLRefused("source_url answered HTTP %d, not the file", response.StatusCode)
	case response.ContentLength == 0:
		return nil, "", mcpAttachmentURLRefused("the file at source_url is empty")
	case response.ContentLength > mcpAttachmentURLMaximumBytes:
		return nil, "", mcpAttachmentTooLarge()
	}
	contentType, err := validateMCPAttachmentResponseType(
		filename, expectedContentType, response.Header.Get("Content-Type"),
	)
	if err != nil {
		return nil, "", err
	}
	content, err := io.ReadAll(io.LimitReader(response.Body, mcpAttachmentURLMaximumBytes+1))
	switch {
	case err != nil:
		return nil, "", mcpAttachmentUnreachable(err)
	case len(content) == 0:
		return nil, "", mcpAttachmentURLRefused("the file at source_url is empty")
	case len(content) > mcpAttachmentURLMaximumBytes:
		return nil, "", mcpAttachmentTooLarge()
	}
	return content, contentType, nil
}

// mcpAttachmentTooLarge is a file at source_url over what one call fetches.
func mcpAttachmentTooLarge() error {
	return mcpAttachmentURLRefused("the file at source_url is over %s; send a larger one with notion-create-file-upload",
		requestByteSize(mcpAttachmentURLMaximumBytes))
}

// mcpAttachmentUnreachable is why source_url gave no answer to take: its
// name leads to this machine or a private network (checked again once the
// name is looked up, as an address written out is before it), isn't found,
// or its host didn't answer, or stopped answering, in time.
func mcpAttachmentUnreachable(err error) error {
	var notFound *net.DNSError
	var timeout net.Error
	switch {
	case errors.Is(err, errOutboundNowhere):
		return mcpAttachmentURLRefused("source_url's host name leads to nothing public that this server finds")
	case errors.Is(err, errOutboundUnsafeDestination):
		return mcpAttachmentURLRefused("source_url isn't a public address: its host name leads to this machine or a private network's address")
	case errors.As(err, &notFound) && notFound.IsNotFound:
		return mcpAttachmentURLRefused("source_url's host name isn't found")
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &timeout) && timeout.Timeout():
		return mcpAttachmentURLRefused("source_url's host didn't answer in time")
	}
	return mcpAttachmentURLRefused("source_url couldn't be reached")
}

func newMCPAttachmentHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = outboundPublicProxy
	transport.MaxResponseHeaderBytes = 64 << 10
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: transport.IdleConnTimeout}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		return outboundPublicDialContext(
			ctx, network, address, "", net.DefaultResolver.LookupNetIP, dialer.DialContext,
		)
	}
	return &http.Client{
		Transport: givenAddresses(transport),
		Timeout:   time.Minute,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// validateMCPAttachmentResponseType is the type a fetched file is kept as:
// the one its filename or content_type names, which its answer's own type,
// when it says one, agrees with — else refused, saying both.
func validateMCPAttachmentResponseType(
	filename, expectedContentType, responseContentType string,
) (string, error) {
	expected, err := normalizeStoredFileContentType(expectedContentType)
	if err != nil {
		return "", errors.Join(errMCPAttachmentInvalid, err)
	}
	responseContentType = strings.TrimSpace(responseContentType)
	if responseContentType == "" {
		return expected, nil
	}
	actual, _, err := mime.ParseMediaType(responseContentType)
	if err == nil {
		actual, err = normalizeStoredFileContentType(actual)
	}
	if err != nil {
		return "", mcpAttachmentURLRefused("source_url answered with a Content-Type that isn't a media type")
	}
	if expected != defaultFileContentType && actual != defaultFileContentType && actual != expected {
		return "", mcpAttachmentURLRefused("the file at source_url is %s, not the %s its filename or content_type names", actual, expected)
	}
	if expected == defaultFileContentType && actual != defaultFileContentType {
		expected = actual
	}
	admitted, err := admitStoredFileType(filename, expected)
	if err != nil {
		return "", errors.Join(errMCPAttachmentInvalid, err)
	}
	return admitted, nil
}
