package api

import (
	"net/http"

	"kubegems.io/library/rest/auth"
	"kubegems.io/library/rest/request"
	"kubegems.io/library/rest/response"
	"kubegems.io/pai/pkg/index/repository"
)

func GetUsername(req *http.Request) string {
	return auth.UsernameFromContext(req.Context())
}

type CommentResponse struct {
	repository.Comment
	Replies []repository.Comment `json:"replies"`
}

func (m *ModelsAPI) ListComments(resp http.ResponseWriter, req *http.Request) {
	source, kind, name, err := DecodeSourceModelName(req)
	if err != nil {
		response.Error(resp, err)
		return
	}
	postid := postidof(source, kind, name)
	withRepliesCount := request.Query(req, "withRepliesCount", false)
	withReplies := request.Query(req, "withReplies", false)

	listOptions := repository.ListCommentOptions{
		CommonListOptions: ParseCommonListOptions(req),
		PostID:            postid,
		ReplyToID:         request.Query(req, "reply", ""),
		WithReplies:       withReplies || withRepliesCount,
	}
	list, err := m.CommentRepository.List(req.Context(), listOptions)
	if err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	total, _ := m.CommentRepository.Count(req.Context(), listOptions)
	response.OK(resp, response.Page[repository.CommentWithAddtional]{
		List:  list,
		Total: total,
		Page:  listOptions.Page,
		Size:  listOptions.Size,
	})
}

func (m *ModelsAPI) CreateComment(resp http.ResponseWriter, req *http.Request) {
	source, kind, name, err := DecodeSourceModelName(req)
	if err != nil {
		response.Error(resp, err)
		return
	}
	postid := postidof(source, kind, name)

	comment := &repository.Comment{}
	if err := request.Body(req, comment); err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	// comment username
	comment.Username = GetUsername(req)
	if err := m.CommentRepository.Create(req.Context(), postid, comment); err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	response.OK(resp, comment)
}

func (m *ModelsAPI) UpdateComment(resp http.ResponseWriter, req *http.Request) {
	comment := &repository.Comment{}
	if err := request.Body(req, comment); err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	comment.ID = request.Path(req, "comment", "")
	// comment username
	comment.Username = GetUsername(req)
	if err := m.CommentRepository.Update(req.Context(), comment); err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	response.OK(resp, comment)
}

func (m *ModelsAPI) DeleteComment(resp http.ResponseWriter, req *http.Request) {
	// check if user is the owner of the comment
	comment := &repository.Comment{
		ID:       request.Path(req, "comment", ""),
		Username: GetUsername(req),
	}
	if err := m.CommentRepository.Delete(req.Context(), comment); err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	response.OK(resp, comment)
}

func (m *ModelsAPI) GetRating(resp http.ResponseWriter, req *http.Request) {
	source, kind, name, err := DecodeSourceModelName(req)
	if err != nil {
		response.Error(resp, err)
		return
	}
	rating, err := m.CommentRepository.Rating(req.Context(), postidof(source, kind, name))
	if err != nil {
		response.BadRequest(resp, err.Error())
		return
	}
	if len(rating) == 0 {
		// return empty rating
		response.OK(resp, repository.Rating{})
		return
	}
	response.OK(resp, rating[0])
}

func postidof(source, kind, name string) string {
	return repository.PostIDOf(source, kind, name)
}
