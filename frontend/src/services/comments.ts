// comments.ts — Comments API service. Wraps all comment-related endpoints.
import { apiDelete, apiFetch, apiGet, apiPost, apiPut } from "@/lib/api-client";
import type {
    CommentResponse,
    CommentsListResponse,
    CommentSortOrder,
    CommentVoteResponse,
    MyCommentsResponse,
    PaginationParams,
} from "@/types";

interface GetCommentsParams extends PaginationParams {
    sort?: CommentSortOrder;
    max_depth?: number;
    anonymous?: boolean;
}

/** GET /notes/:id/comments — Threaded comments for a note. */
export function getNoteComments(
    noteId: number,
    params?: GetCommentsParams
): Promise<CommentsListResponse> {
    const query = new URLSearchParams();
    if (params?.page) query.set("page", String(params.page));
    if (params?.limit) query.set("limit", String(params.limit));
    if (params?.sort) query.set("sort", params.sort);
    if (params?.max_depth) query.set("max_depth", String(params.max_depth));
    const qs = query.toString();
    const path = `/notes/${noteId}/comments${qs ? `?${qs}` : ""}`;
    if (params?.anonymous) {
        return apiFetch(path, { method: "GET", credentials: "omit" });
    }
    return apiGet(path);
}

/** GET /comments/:id — Single comment with subtree. */
export function getComment(commentId: number): Promise<CommentResponse> {
    return apiGet(`/comments/${commentId}`);
}

/** POST /notes/:id/comments — Create a comment or reply. */
export function createComment(
    noteId: number,
    body: string,
    parentId?: number
): Promise<CommentResponse> {
    const payload: { body: string; parent_id?: number } = { body };
    if (parentId) payload.parent_id = parentId;
    return apiPost(`/notes/${noteId}/comments`, payload);
}

/** PUT /comments/:id — Edit own comment. */
export function editComment(
    commentId: number,
    body: string
): Promise<{ comment_id: number; body: string; is_edited: boolean }> {
    return apiPut(`/comments/${commentId}`, { body });
}

/** DELETE /comments/:id — Soft-delete own comment. */
export function deleteComment(
    commentId: number
): Promise<{ message: string }> {
    return apiDelete(`/comments/${commentId}`);
}

/** POST /comments/:id/vote — Vote on a comment. */
export function voteComment(
    commentId: number,
    value: 1 | -1
): Promise<CommentVoteResponse> {
    return apiPost(`/comments/${commentId}/vote`, { value });
}

/** DELETE /comments/:id/vote — Remove vote from a comment. */
export function removeCommentVote(
    commentId: number
): Promise<{ message: string }> {
    return apiDelete(`/comments/${commentId}/vote`);
}

/** POST /comments/:id/pin — Pin a comment (admin only). */
export function pinComment(
    commentId: number
): Promise<{ message: string }> {
    return apiPost(`/comments/${commentId}/pin`);
}

/** DELETE /comments/:id/pin — Unpin a comment (admin only). */
export function unpinComment(
    commentId: number
): Promise<{ message: string }> {
    return apiDelete(`/comments/${commentId}/pin`);
}

/** GET /me/comments — Own comments (flat, paginated). */
export function getMyComments(
    params?: PaginationParams
): Promise<MyCommentsResponse> {
    const query = new URLSearchParams();
    if (params?.page) query.set("page", String(params.page));
    if (params?.limit) query.set("limit", String(params.limit));
    const qs = query.toString();
    return apiGet(`/me/comments${qs ? `?${qs}` : ""}`);
}

/** GET /users/:id/comments — Public user comments (flat, paginated). */
export function getUserComments(
    userId: number,
    params?: PaginationParams
): Promise<MyCommentsResponse> {
    const query = new URLSearchParams();
    if (params?.page) query.set("page", String(params.page));
    if (params?.limit) query.set("limit", String(params.limit));
    const qs = query.toString();
    return apiGet(`/users/${userId}/comments${qs ? `?${qs}` : ""}`);
}
