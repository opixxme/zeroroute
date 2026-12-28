export function errorAdvice(status?: number): string {
  switch (status) {
    case 400: case 422: return 'Check the request format and supported model parameters.'
    case 401: return 'Check the API key or reconnect the account.'
    case 402: return 'Check the provider balance and billing settings.'
    case 403: return 'Check account permissions and model access.'
    case 404: return 'Check the provider URL and model ID.'
    case 408: case 504: return 'Check provider latency and the request timeout.'
    case 413: return 'Reduce the prompt or attachment size.'
    case 429: return 'Check quota and rate limits. Wait before retrying.'
    default: return status && status >= 500 && status < 600
      ? 'Check provider service status before retrying.'
      : 'Review the request details and connection settings.'
  }
}
