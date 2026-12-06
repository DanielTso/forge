"""Middleware that runs before Django's own."""

from collections.abc import Callable

from django.http import HttpRequest, HttpResponseBase, JsonResponse

Handler = Callable[[HttpRequest], HttpResponseBase]


def healthz(get_response: Handler) -> Handler:
    """Answer /healthz first, before host validation and HTTPS redirects.

    Health checks call the app by IP address (Docker's HEALTHCHECK, Kubernetes probes), which
    DJANGO_ALLOWED_HOSTS would otherwise reject.
    """

    def middleware(request: HttpRequest) -> HttpResponseBase:
        if request.path == "/healthz":
            return JsonResponse({"status": "ok"})
        return get_response(request)

    return middleware
