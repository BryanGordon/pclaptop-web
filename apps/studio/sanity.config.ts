import {defineConfig} from 'sanity'
import {structureTool} from 'sanity/structure'
import {visionTool} from '@sanity/vision'
import {schemaTypes} from './schemaTypes'

export default defineConfig({
  name: 'pclaptop',
  title: 'PC Laptop CMS',
  projectId: '8egd5wh9',
  dataset: 'production',
  plugins: [
    structureTool({
      structure: (S) =>
        S.list()
          .title('Contenido')
          .items([
            S.listItem()
              .title('Catálogo')
              .child(
                S.list()
                  .title('Catálogo')
                  .items([
                    S.documentTypeListItem('product').title('Productos'),
                    S.documentTypeListItem('category').title('Categorías'),
                  ]),
              ),
            S.divider(),
            S.listItem()
              .title('Vocabulario de filtros')
              .child(
                S.document()
                  .schemaType('filterVocabulary')
                  .documentId('filterVocabulary'),
              ),
          ]),
    }),
    visionTool(),
  ],
  schema: {
    types: schemaTypes,
  },
})
