package api

import (
	"net/http"

	route "kubegems.io/library/rest/api"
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
	postid := postidof(DecodeSourceModelName(req))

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
	postid := postidof(DecodeSourceModelName(req))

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
	postid := postidof(DecodeSourceModelName(req))

	rating, err := m.CommentRepository.Rating(req.Context(), postid)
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

func postidof(source, name string) string {
	return source + "/" + name
}

func (m *ModelsAPI) registerCommentsRoute() *route.Group {
	return route.
		NewGroup("/comments").Tag("comments").
		AddRoutes(
			route.GET("").To(m.ListComments).
				Doc("list comments").
				Response([]repository.Comment{}).
				Paged().
				Parameters(
					route.QueryParameter("reply", "reply id,list comments reply to the id").Optional(),
					route.QueryParameter("withReplies", "with replies in list result").Optional().DataType("boolean"),
					route.QueryParameter("withRepliesCount", "with replies count in list result").Optional().DataType("boolean"),
				),
			route.POST("").To(m.CreateComment).Doc("create comment").Parameters(
				route.BodyParameter("comment", repository.Comment{}).Desc(
					"To add a comment,keep field 'replyTo' empty;"+
						"To add a reply comment,set field 'replyTo.rootID' to the comment id;"+
						"To add a reply to reply,set field 'replyTo.rootID'"+
						" to the top comment id and field 'replyTo.id' to the reply id.",
				),
			),
			route.PUT("/{comment}").To(m.UpdateComment).Doc("update comment").Parameters(
				route.PathParameter("comment", "comment id"),
				route.BodyParameter("comment", repository.Comment{}),
			),
			route.DELETE("/{comment}").To(m.DeleteComment).Doc("delete comment").Parameters(
				route.PathParameter("comment", "comment id"),
			),
		)
}
