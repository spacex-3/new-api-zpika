/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
export type ExampleLanguage = 'curl' | 'python' | 'typescript' | 'javascript'
export type MediaExample = {
  type: string
  path: string
  method: string
  label:
    | 'Asynchronous image'
    | 'Synchronous image'
    | 'Reference image'
    | 'Video generation'
  body: Record<string, unknown>
  queryPath?: string
}

// Model metadata can opt a new public model into an existing wire contract via
// endpoints (image-task, seedance-video-task, minimax-video-task). This is display
// configuration only; it never registers routes or changes request handling.
// Keep name fallbacks for existing catalogs, never infer from tags/vendor names.
export function mediaApiExamples(
  modelName: string,
  endpointTypes: readonly string[] = []
): MediaExample[] {
  const name = modelName.toLowerCase()
  const template = endpointTypes.find((type) =>
    ['image-task', 'seedance-video-task', 'minimax-video-task'].includes(type)
  )
  if (
    template === 'image-task' ||
    (!template &&
      [
        'gemini-3-pro-image-preview',
        'gemini-3.1-flash-image-preview',
        'gemini-nano-banana-3',
      ].includes(name))
  ) {
    const body = {
      model: modelName,
      prompt: 'A serene koi pond at sunset.',
      size: '1:1',
      quality: '1k',
      n: 1,
      response_format: 'url',
    }
    return [
      {
        type: 'image-async',
        label: 'Asynchronous image',
        path: '/v1/images/generations',
        method: 'POST',
        body: { ...body, async: true },
        queryPath: '/v1/images/generations/TASK_ID',
      },
      {
        type: 'image-sync',
        label: 'Synchronous image',
        path: '/v1/images/generations',
        method: 'POST',
        body,
      },
      {
        type: 'image-edit',
        label: 'Reference image',
        path: '/v1/images/edits',
        method: 'POST',
        body: {
          ...body,
          prompt: 'Keep the subject and replace the background with a beach.',
          images: ['https://example.com/reference.png'],
          async: true,
        },
        queryPath: '/v1/images/edits/TASK_ID',
      },
    ]
  }
  const seedance =
    template === 'seedance-video-task' ||
    (!template &&
      [
        'doubao-seedance-2-0-260128',
        'doubao-seedance-2-0-fast-260128',
        'doubao-seedance-2-0-mini-260615',
        'doubao-seedance-2-5-260628',
      ].includes(name))
  const minimax =
    template === 'minimax-video-task' || (!template && name === 'minimax-h3')
  if (!seedance && !minimax) return []
  const prompt = 'A slow camera move along a quiet beach at sunset.'
  const body: Record<string, unknown> = seedance
    ? {
        model: modelName,
        prompt,
        duration: 5,
        metadata: { resolution: '720p', ratio: '16:9' },
      }
    : {
        model: modelName,
        prompt,
        duration: 5,
        resolution: '768P',
        aspect_ratio: '16:9',
      }
  const reference = seedance
    ? {
        ...body,
        metadata: {
          resolution: '720p',
          ratio: '16:9',
          content: [
            {
              type: 'image_url',
              image_url: { url: 'https://example.com/reference.png' },
              role: 'reference_image',
            },
          ],
        },
      }
    : { ...body, reference_image_urls: ['https://example.com/reference.png'] }
  return [
    {
      type: 'video',
      label: 'Video generation',
      path: '/v1/videos',
      method: 'POST',
      body,
      queryPath: '/v1/videos/TASK_ID',
    },
    {
      type: 'video-reference',
      label: 'Reference image',
      path: '/v1/videos',
      method: 'POST',
      body: reference,
      queryPath: '/v1/videos/TASK_ID',
    },
  ]
}

// These are displayed examples only; rendering the page never submits a task.
export function mediaHttpExample(
  lang: ExampleLanguage,
  url: string,
  body?: Record<string, unknown>
): string {
  const method = body ? 'POST' : 'GET'
  const json = body ? JSON.stringify(body, null, 2) : undefined
  if (lang === 'curl') {
    const lines = [
      `curl --request ${method} '${url.replaceAll("'", "'\\''")}' \\`,
      '  --header "Authorization: Bearer $NEW_API_KEY"',
    ]
    if (json) {
      lines.push(
        '  --header "Content-Type: application/json"',
        `  --data '${json.replaceAll("'", "'\\''")}'`
      )
    }
    return lines
      .map((line, index) =>
        index > 0 && index < lines.length - 1 ? `${line} \\` : line
      )
      .join('\n')
  }
  if (lang === 'python') {
    return [
      'import json',
      'import os',
      'import urllib.request',
      '',
      ...(json
        ? [
            `payload = json.loads(r'''${json.replaceAll("'", '\\u0027')}''')`,
            '',
          ]
        : []),
      'request = urllib.request.Request(',
      `    ${JSON.stringify(url)},`,
      `    method="${method}",`,
      ...(json ? ['    data=json.dumps(payload).encode("utf-8"),'] : []),
      '    headers={',
      '        "Authorization": "Bearer " + os.environ["NEW_API_KEY"],',
      ...(json ? ['        "Content-Type": "application/json",'] : []),
      '    },',
      ')',
      'with urllib.request.urlopen(request, timeout=600) as response:',
      '    print(json.load(response))',
    ].join('\n')
  }
  return [
    `const response = await fetch(${JSON.stringify(url)}, {`,
    `  method: '${method}',`,
    '  headers: {',
    '    Authorization: `Bearer ${process.env.NEW_API_KEY}`,',
    ...(json ? ["    'Content-Type': 'application/json',"] : []),
    '  },',
    ...(json ? [`  body: JSON.stringify(${json}),`] : []),
    '})',
    'if (!response.ok) throw new Error(await response.text())',
    'console.log(await response.json())',
  ].join('\n')
}
